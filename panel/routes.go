package panel

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/TwiN/gatus/v5/config"
	"github.com/TwiN/gatus/v5/config/endpoint"
	"github.com/TwiN/gatus/v5/storage"
	"github.com/TwiN/gatus/v5/storage/store"
	"github.com/TwiN/gatus/v5/storage/store/common/paging"
	"github.com/gofiber/fiber/v2"
	"gopkg.in/yaml.v3"
)

const (
	numberOfResults = 30

	// maximumTestTimeout has to stay below the write timeout of the server (15s)
	maximumTestTimeout = 10 * time.Second
)

var errUnknownChannel = errors.New("unknown channel")

// RegisterRoutes adds the page and the API of the panel to the router
func RegisterRoutes(app *fiber.App, cfg *config.Config, page fiber.Handler) {
	app.Get("/admin", page)
	// Whatever is in the running configuration but not in this file was defined outside the panel
	loaded, err := read()
	if err != nil {
		loaded = &File{}
	}
	router := app.Group("/api/panel", requireEnabled)
	router.Get("/session", handleSession)
	router.Post("/login", handleLogin)
	router.Post("/logout", handleLogout)
	router.Use(requireSession)
	router.Get("/monitors", handleListMonitors(cfg, loaded))
	router.Post("/monitors", handleSaveMonitor)
	router.Post("/monitors/test", handleTestMonitor)
	router.Put("/monitors/:key", handleSaveMonitor)
	router.Delete("/monitors/:key", handleDeleteMonitor)
	router.Put("/monitors/:key/enabled", handleSetMonitorEnabled)
	router.Get("/channels", handleListChannels(cfg, loaded))
	router.Put("/channels/:type", handleSaveChannel)
	router.Delete("/channels/:type", handleDeleteChannel)
	router.Post("/channels/:type/test", handleTestChannel)
}

func read() (*File, error) {
	directory, err := configDirectory()
	if err != nil {
		return nil, err
	}
	fileMutex.Lock()
	defer fileMutex.Unlock()
	return readFile(filepath.Join(directory, FileName))
}

// respond translates the outcome of a change into a response
func respond(c *fiber.Ctx, err error) error {
	if errors.Is(err, errMonitorNotFound) {
		return sendError(c, fiber.StatusNotFound, "This monitor does not exist anymore, or it is defined in another configuration file")
	} else if err != nil {
		return sendError(c, fiber.StatusBadRequest, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func monitorKey(c *fiber.Ctx) string {
	if unescaped, err := url.PathUnescape(c.Params("key")); err == nil {
		return unescaped
	}
	return c.Params("key")
}

//////////////
// Monitors //
//////////////

type monitorView struct {
	*Monitor
	Key       string       `json:"key"`
	Managed   bool         `json:"managed"` // false if defined in a file that the panel doesn't manage
	Results   []resultView `json:"results"`
	DownSince *time.Time   `json:"downSince"`
}

type resultView struct {
	Success    bool                        `json:"success"`
	Timestamp  time.Time                   `json:"timestamp"`
	Duration   int64                       `json:"duration"` // in milliseconds
	Status     int                         `json:"status"`
	Errors     []string                    `json:"errors"`
	Conditions []*endpoint.ConditionResult `json:"conditions"`
}

func toResultView(result *endpoint.Result) resultView {
	return resultView{
		Success:    result.Success,
		Timestamp:  result.Timestamp,
		Duration:   result.Duration.Milliseconds(),
		Status:     result.HTTPStatus,
		Errors:     result.Errors,
		Conditions: result.ConditionResults,
	}
}

func handleListMonitors(cfg *config.Config, loaded *File) fiber.Handler {
	return func(c *fiber.Ctx) error {
		file, err := read()
		if err != nil {
			return sendError(c, fiber.StatusInternalServerError, err.Error())
		}
		views := make([]*monitorView, 0, len(cfg.Endpoints))
		for _, monitor := range file.Endpoints {
			views = append(views, &monitorView{Monitor: monitor, Key: monitor.Key(), Managed: true})
		}
		for _, ep := range cfg.Endpoints {
			// A monitor of the panel that was just deleted may still be running until the configuration is reloaded
			if loaded.indexOf(ep.Key()) != -1 || file.indexOf(ep.Key()) != -1 {
				continue
			}
			enabled := ep.IsEnabled()
			views = append(views, &monitorView{Key: ep.Key(), Monitor: &Monitor{
				Name: ep.Name, Group: ep.Group, URL: ep.URL, Interval: ep.Interval.String(), Enabled: &enabled,
			}})
		}
		for _, view := range views {
			addStatus(view)
		}
		return c.JSON(views)
	}
}

func addStatus(view *monitorView) {
	view.Results = []resultView{}
	params := paging.NewEndpointStatusParams().WithResults(1, numberOfResults).WithEvents(1, storage.DefaultMaximumNumberOfEvents)
	status, err := store.Get().GetEndpointStatusByKey(view.Key, params)
	if err != nil || status == nil {
		return // not monitored yet
	}
	for _, result := range status.Results {
		view.Results = append(view.Results, toResultView(result))
	}
	if length := len(status.Events); length > 0 && status.Events[length-1].Type == endpoint.EventUnhealthy {
		view.DownSince = &status.Events[length-1].Timestamp
	}
}

// handleSaveMonitor creates a monitor, or replaces the one whose key is in the path
func handleSaveMonitor(c *fiber.Ctx) error {
	monitor, err := parseMonitor(c)
	if err != nil {
		return respond(c, err)
	}
	return respond(c, update(func(file *File) error {
		index := len(file.Endpoints)
		if previousKey := monitorKey(c); len(previousKey) > 0 {
			if index = file.indexOf(previousKey); index == -1 {
				return errMonitorNotFound
			}
			file.Endpoints[index] = monitor
		} else {
			file.Endpoints = append(file.Endpoints, monitor)
		}
		for i := range file.Endpoints {
			if i != index && file.Endpoints[i].Key() == monitor.Key() {
				return errors.New("There is already a monitor with this name in this group")
			}
		}
		return nil
	}))
}

func handleDeleteMonitor(c *fiber.Ctx) error {
	return respond(c, update(func(file *File) error {
		index := file.indexOf(monitorKey(c))
		if index == -1 {
			return errMonitorNotFound
		}
		file.Endpoints = append(file.Endpoints[:index], file.Endpoints[index+1:]...)
		return nil
	}))
}

func handleSetMonitorEnabled(c *fiber.Ctx) error {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return respond(c, errors.New("invalid request"))
	}
	return respond(c, update(func(file *File) error {
		index := file.indexOf(monitorKey(c))
		if index == -1 {
			return errMonitorNotFound
		}
		file.Endpoints[index].Enabled = &body.Enabled
		return nil
	}))
}

// handleTestMonitor runs the check of a monitor once, without saving anything
func handleTestMonitor(c *fiber.Ctx) error {
	monitor, err := parseMonitor(c)
	if err != nil {
		return respond(c, err)
	}
	monitor.Alerts = nil
	data, err := yaml.Marshal(monitor)
	if err != nil {
		return respond(c, err)
	}
	ep := &endpoint.Endpoint{}
	if err = yaml.Unmarshal(data, ep); err != nil {
		return respond(c, err)
	}
	if err = ep.ValidateAndSetDefaults(); err != nil {
		return respond(c, err)
	}
	ep.ClientConfig.Timeout = min(ep.ClientConfig.Timeout, maximumTestTimeout)
	result := ep.EvaluateHealth()
	ep.Close()
	return c.JSON(toResultView(result))
}

func parseMonitor(c *fiber.Ctx) (*Monitor, error) {
	monitor := &Monitor{}
	if err := c.BodyParser(monitor); err != nil {
		return nil, errors.New("invalid request")
	}
	monitor.Name, monitor.Group, monitor.URL = strings.TrimSpace(monitor.Name), strings.TrimSpace(monitor.Group), strings.TrimSpace(monitor.URL)
	if len(monitor.Name) == 0 {
		return nil, errors.New("The monitor needs a name")
	}
	if monitor.Client != nil && *monitor.Client == (Client{}) {
		monitor.Client = nil
	}
	// A site that doesn't answer has the status 0, so without this it would be up for conditions like [STATUS] < 400
	isWebsite := strings.HasPrefix(monitor.URL, "http://") || strings.HasPrefix(monitor.URL, "https://")
	if isWebsite && monitor.DNS == nil && !strings.Contains(strings.Join(monitor.Conditions, " "), "[CONNECTED]") {
		monitor.Conditions = append([]string{"[CONNECTED] == true"}, monitor.Conditions...)
	}
	for _, monitorAlert := range monitor.Alerts {
		if monitorAlert == nil || findChannelType(monitorAlert.Type) == nil {
			return nil, errUnknownChannel
		}
	}
	return monitor, nil
}
