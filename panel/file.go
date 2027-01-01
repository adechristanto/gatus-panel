package panel

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TwiN/gatus/v5/config"
	"github.com/TwiN/gatus/v5/config/key"
	"gopkg.in/yaml.v3"
)

const (
	fileHeader = "# Managed by the control panel. Changes made here by hand may be overwritten.\n"

	// minimumInterval protects both the small server Gatus runs on and the monitored one
	minimumInterval = 10 * time.Second
)

var (
	// fileMutex serializes every read-modify-write of the panel's file
	fileMutex sync.Mutex

	errMonitorNotFound = errors.New("monitor not found")
)

// File is the content of the panel's file. It only uses keys that Gatus itself understands.
type File struct {
	Alerting  *Alerting  `yaml:"alerting,omitempty"`
	Endpoints []*Monitor `yaml:"endpoints"`
}

// Alerting contains the notification channels managed by the panel
type Alerting struct {
	Telegram *Telegram `yaml:"telegram,omitempty"`
	Email    *Email    `yaml:"email,omitempty"`
}

// Telegram mirrors the configuration of Gatus' telegram provider
type Telegram struct {
	Token string `yaml:"token" json:"token,omitempty"`
	ID    string `yaml:"id" json:"id"`
}

// Email mirrors the configuration of Gatus' email provider
type Email struct {
	From     string `yaml:"from" json:"from"`
	Username string `yaml:"username,omitempty" json:"username"`
	Password string `yaml:"password,omitempty" json:"password,omitempty"`
	Host     string `yaml:"host" json:"host"`
	Port     int    `yaml:"port" json:"port"`
	To       string `yaml:"to" json:"to"`
}

// Monitor mirrors the parts of endpoint.Endpoint that can be edited in the panel
type Monitor struct {
	Name       string            `yaml:"name" json:"name"`
	Group      string            `yaml:"group,omitempty" json:"group"`
	Enabled    *bool             `yaml:"enabled,omitempty" json:"enabled"`
	URL        string            `yaml:"url" json:"url"`
	Method     string            `yaml:"method,omitempty" json:"method"`
	Body       string            `yaml:"body,omitempty" json:"body"`
	Headers    map[string]string `yaml:"headers,omitempty" json:"headers"`
	DNS        *DNS              `yaml:"dns,omitempty" json:"dns"`
	Interval   string            `yaml:"interval" json:"interval"`
	Conditions []string          `yaml:"conditions" json:"conditions"`
	Client     *Client           `yaml:"client,omitempty" json:"client"`
	Alerts     []*Alert          `yaml:"alerts,omitempty" json:"alerts"`
}

// DNS mirrors dns.Config
type DNS struct {
	QueryType string `yaml:"query-type" json:"queryType"`
	QueryName string `yaml:"query-name" json:"queryName"`
}

// Client mirrors the parts of client.Config that can be edited in the panel
type Client struct {
	Timeout  string `yaml:"timeout,omitempty" json:"timeout"`
	Insecure bool   `yaml:"insecure,omitempty" json:"insecure"`
}

// Alert mirrors the parts of alert.Alert that can be edited in the panel
type Alert struct {
	Type             string `yaml:"type" json:"type"`
	FailureThreshold int    `yaml:"failure-threshold" json:"failureThreshold"`
	SuccessThreshold int    `yaml:"success-threshold" json:"successThreshold"`
	SendOnResolved   bool   `yaml:"send-on-resolved" json:"sendOnResolved"`
	ReminderInterval string `yaml:"minimum-reminder-interval,omitempty" json:"reminderInterval"`
}

// Key returns the key that Gatus will give to the monitor
func (m *Monitor) Key() string {
	return key.ConvertGroupAndNameToKey(m.Group, m.Name)
}

func (f *File) indexOf(monitorKey string) int {
	for i, monitor := range f.Endpoints {
		if monitor.Key() == monitorKey {
			return i
		}
	}
	return -1
}

func readFile(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &File{}, nil
	} else if err != nil {
		return nil, err
	}
	file := &File{}
	// KnownFields makes sure that a hand-written setting is never silently dropped by the next save
	decoder := yaml.NewDecoder(strings.NewReader(strings.ReplaceAll(string(data), "$$", "$")))
	decoder.KnownFields(true)
	if err = decoder.Decode(file); err != nil {
		return nil, fmt.Errorf("%s contains something the panel does not manage, move it to another file: %w", FileName, err)
	}
	return file, nil
}

func encodeFile(file *File) ([]byte, error) {
	if file.Endpoints == nil {
		file.Endpoints = []*Monitor{}
	}
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(file); err != nil {
		return nil, err
	}
	// Gatus expands environment variables in its configuration, and $$ is a literal $
	return []byte(fileHeader + strings.ReplaceAll(buffer.String(), "$", "$$")), nil
}

// writeFile replaces the file atomically, so that Gatus can never read a half-written configuration
func writeFile(path string, file *File) error {
	data, err := encodeFile(file)
	if err != nil {
		return err
	}
	// The file holds credentials, hence 0600. The extension makes sure that Gatus ignores the temporary file.
	temporaryPath := path + ".tmp"
	if err = os.WriteFile(temporaryPath, data, 0600); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

// update applies a change to the panel's file, but only if Gatus accepts the configuration that results from it
func update(change func(file *File) error) error {
	fileMutex.Lock()
	defer fileMutex.Unlock()
	directory, err := configDirectory()
	if err != nil {
		return err
	}
	path := filepath.Join(directory, FileName)
	file, err := readFile(path)
	if err != nil {
		return err
	}
	if err = change(file); err != nil {
		return err
	}
	if err = validate(directory, file); err != nil {
		return err
	}
	if err = writeFile(path, file); err != nil {
		return err
	}
	requestReload()
	return nil
}

// validate makes sure that Gatus will accept the configuration once the file has been saved
func validate(directory string, file *File) error {
	for _, monitor := range file.Endpoints {
		if duration, err := time.ParseDuration(monitor.Interval); err != nil || duration < minimumInterval {
			return fmt.Errorf("%s: the interval must be at least %s", monitor.Name, minimumInterval)
		}
	}
	data, err := encodeFile(file)
	if err != nil {
		return err
	}
	cfg, err := config.ValidateDirectoryWithFile(directory, FileName, data)
	if err != nil {
		return err
	}
	// Gatus only logs a warning when a provider is invalid, and then sends no alerts at all
	if file.Alerting != nil && file.Alerting.Telegram != nil && cfg.Alerting.Telegram == nil {
		return errors.New("the Telegram settings are not valid")
	}
	if file.Alerting != nil && file.Alerting.Email != nil && cfg.Alerting.Email == nil {
		return errors.New("the email settings are not valid")
	}
	return nil
}
