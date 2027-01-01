package panel

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TwiN/gatus/v5/config"
	"github.com/gofiber/fiber/v2"
)

const testPassword = "correct-horse-battery"

type client struct {
	t         *testing.T
	app       *fiber.App
	directory string
	cookie    string
}

func newClient(t *testing.T, files map[string]string) *client {
	t.Helper()
	directory := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(PasswordEnvVar, testPassword)
	t.Setenv(configPathEnvVar, directory)
	defaultGuard = &guard{sessions: make(map[[32]byte]time.Time), failedLogins: make(map[string][]time.Time)}
	config.AllowNoEndpoints = true
	t.Cleanup(func() { config.AllowNoEndpoints = false })
	if err := Initialize(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfiguration(directory)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	RegisterRoutes(app, cfg, func(c *fiber.Ctx) error { return c.SendStatus(200) })
	return &client{t: t, app: app, directory: directory}
}

func (c *client) call(method, path, body string) (int, string) {
	c.t.Helper()
	request := httptest.NewRequest(method, "/api/panel"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(requestHeader, "1")
	if len(c.cookie) > 0 {
		request.Header.Set("Cookie", c.cookie)
	}
	response, err := c.app.Test(request, 15000)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	if cookie := response.Header.Get("Set-Cookie"); len(cookie) > 0 {
		c.cookie = strings.Split(cookie, ";")[0]
	}
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

func (c *client) expect(expectedStatus int, method, path, body string) string {
	c.t.Helper()
	status, response := c.call(method, path, body)
	if status != expectedStatus {
		c.t.Fatalf("%s %s: expected %d, got %d: %s", method, path, expectedStatus, status, response)
	}
	return response
}

func (c *client) login() *client {
	c.t.Helper()
	c.expect(204, "POST", "/login", `{"password":"`+testPassword+`"}`)
	return c
}

func (c *client) file() string {
	c.t.Helper()
	data, err := os.ReadFile(filepath.Join(c.directory, FileName))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(data)
}

func monitorJSON(name, url, interval string) string {
	data, _ := json.Marshal(Monitor{Name: name, URL: url, Interval: interval, Conditions: []string{"[CONNECTED] == true"}})
	return string(data)
}

func TestPanelIsOffWithoutProperSetup(t *testing.T) {
	for name, environment := range map[string][2]string{
		"no-password":     {"", t.TempDir()},
		"short-password":  {"short", t.TempDir()},
		"not-a-directory": {testPassword, filepath.Join(t.TempDir(), "config.yaml")},
		"no-path":         {testPassword, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(PasswordEnvVar, environment[0])
			t.Setenv(configPathEnvVar, environment[1])
			if Enabled() {
				t.Error("expected the panel to be off")
			}
			if err := Initialize(); err != nil {
				t.Error("Gatus must still start, got", err)
			}
			app := fiber.New()
			RegisterRoutes(app, &config.Config{}, func(c *fiber.Ctx) error { return nil })
			c := &client{t: t, app: app}
			c.expect(404, "POST", "/login", `{"password":""}`)
			c.expect(404, "GET", "/monitors", "")
			if response := c.expect(200, "GET", "/session", ""); !strings.Contains(response, `"enabled":false`) {
				t.Error("unexpected session:", response)
			}
		})
	}
}

func TestAuthentication(t *testing.T) {
	c := newClient(t, nil)
	for _, route := range [][2]string{
		{"GET", "/monitors"}, {"POST", "/monitors"}, {"POST", "/monitors/test"}, {"PUT", "/monitors/a"}, {"DELETE", "/monitors/a"},
		{"PUT", "/monitors/a/enabled"}, {"GET", "/channels"}, {"PUT", "/channels/email"}, {"DELETE", "/channels/email"}, {"POST", "/channels/email/test"},
	} {
		c.expect(401, route[0], route[1], "{}")
	}
	c.login().expect(200, "GET", "/monitors", "")
	request := httptest.NewRequest("DELETE", "/api/panel/monitors/a", nil)
	request.Header.Set("Cookie", c.cookie)
	if response, err := c.app.Test(request); err != nil || response.StatusCode != 403 {
		t.Error("a request without the header must be refused, got", response.StatusCode, err)
	}
	stolen := c.cookie
	c.expect(204, "POST", "/logout", "")
	c.cookie = stolen
	c.expect(401, "GET", "/monitors", "")
	for i := 0; i < maximumFailedLogins; i++ {
		c.expect(401, "POST", "/login", `{"password":"wrong"}`)
	}
	c.expect(429, "POST", "/login", `{"password":"`+testPassword+`"}`)
}

func TestMonitors(t *testing.T) {
	c := newClient(t, map[string]string{"config.yaml": `endpoints: [{name: by-hand, url: "tcp://127.0.0.1:1", conditions: ["[CONNECTED] == true"]}]`}).login()
	c.expect(204, "POST", "/monitors", monitorJSON("first", "tcp://127.0.0.1:1", "1m"))
	select {
	case <-reloadRequests:
	default:
		t.Error("expected a reload to be requested")
	}
	before := c.file()
	for name, body := range map[string]string{
		"duplicate":           monitorJSON("First", "tcp://127.0.0.1:1", "1m"),
		"duplicate-of-a-file": monitorJSON("by-hand", "tcp://127.0.0.1:1", "1m"),
		"unknown-type":        monitorJSON("x", "nope", "1m"),
		"no-name":             monitorJSON(" ", "tcp://127.0.0.1:1", "1m"),
		"interval-too-short":  monitorJSON("x", "tcp://127.0.0.1:1", "1s"),
		"invalid-interval":    monitorJSON("x", "tcp://127.0.0.1:1", "often"),
		"no-conditions":       `{"name":"x","url":"tcp://127.0.0.1:1","interval":"1m"}`,
		"invalid-condition":   `{"name":"x","url":"tcp://127.0.0.1:1","interval":"1m","conditions":["nope"]}`,
		"unknown-channel":     `{"name":"x","url":"tcp://127.0.0.1:1","interval":"1m","conditions":["[CONNECTED] == true"],"alerts":[{"type":"pagerduty"}]}`,
		"null-alert":          `{"name":"x","url":"tcp://127.0.0.1:1","interval":"1m","conditions":["[CONNECTED] == true"],"alerts":[null]}`,
		"not-json":            `{`,
	} {
		t.Run(name, func(t *testing.T) {
			c.expect(400, "POST", "/monitors", body)
			if c.file() != before {
				t.Error("the file must not change")
			}
		})
	}
	c.expect(404, "PUT", "/monitors/_by-hand", monitorJSON("by-hand", "tcp://127.0.0.1:2", "1m"))
	c.expect(404, "DELETE", "/monitors/_by-hand", "")
	c.expect(204, "PUT", "/monitors/_first", monitorJSON("renamed", "tcp://127.0.0.1:2", "30s"))
	c.expect(204, "PUT", "/monitors/_renamed/enabled", `{"enabled":false}`)
	var views []monitorView
	if err := json.Unmarshal([]byte(c.expect(200, "GET", "/monitors", "")), &views); err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 || views[0].Key != "_renamed" || !views[0].Managed || *views[0].Enabled || views[1].Key != "_by-hand" || views[1].Managed {
		t.Errorf("unexpected monitors: %+v", views)
	}
	c.expect(204, "DELETE", "/monitors/_renamed", "")
	if strings.Contains(c.file(), "renamed") {
		t.Error("the monitor should have been deleted")
	}
}

func TestDollarSignsAreNotExpanded(t *testing.T) {
	t.Setenv("SECRET", "leaked")
	c := newClient(t, nil).login()
	c.expect(204, "POST", "/monitors", `{"name":"a","url":"http://127.0.0.1:1","interval":"1m","headers":{"X":"$SECRET $$ ${SECRET}"},"conditions":["[STATUS] == 200"]}`)
	cfg, err := config.LoadConfiguration(c.directory)
	if err != nil {
		t.Fatal(err)
	}
	if value := cfg.Endpoints[0].Headers["X"]; value != "$SECRET $$ ${SECRET}" {
		t.Error("unexpected header in Gatus:", value)
	}
	if response := c.expect(200, "GET", "/monitors", ""); !strings.Contains(response, "$SECRET $$ ${SECRET}") {
		t.Error("unexpected header in the panel:", response)
	}
}

func TestHandWrittenSettingsInPanelFileAreNotLost(t *testing.T) {
	content := "ui: {title: Mine}\nendpoints: []\n"
	c := newClient(t, map[string]string{FileName: content}).login()
	c.expect(400, "POST", "/monitors", monitorJSON("a", "tcp://127.0.0.1:1", "1m"))
	if c.file() != content {
		t.Error("the file must not change")
	}
}

func TestChannels(t *testing.T) {
	c := newClient(t, nil).login()
	c.expect(400, "PUT", "/channels/telegram", `{"id":"1"}`)
	c.expect(404, "GET", "/nope", "")
	c.expect(400, "PUT", "/channels/pagerduty", `{}`)
	c.expect(400, "PUT", "/channels/email", `{"host":"smtp.example.org","port":0,"from":"a@example.org","to":"b@example.org"}`)
	c.expect(204, "PUT", "/channels/telegram", `{"token":"s3cret","id":"1"}`)
	c.expect(204, "PUT", "/channels/telegram", `{"token":"","id":"2"}`)
	c.expect(204, "PUT", "/channels/email", `{"host":"smtp.example.org","port":587,"password":"s3cret","from":"a@example.org","to":"b@example.org"}`)
	c.expect(400, "PUT", "/channels/email", `{"host":"evil.example.org","port":587,"from":"a@example.org","to":"b@example.org"}`)
	if response := c.expect(200, "GET", "/channels", ""); strings.Contains(response, "s3cret") || !strings.Contains(response, `"hasSecret":{"email":true,"telegram":true}`) {
		t.Error("unexpected channels:", response)
	}
	if strings.Count(c.file(), "s3cret") != 2 || !strings.Contains(c.file(), `id: "2"`) {
		t.Error("the secrets should have been kept:", c.file())
	}
	c.expect(204, "POST", "/monitors", `{"name":"a","url":"tcp://127.0.0.1:1","interval":"1m","conditions":["[CONNECTED] == true"],"alerts":[{"type":"telegram"},{"type":"email"}]}`)
	c.expect(204, "DELETE", "/channels/telegram", "")
	if strings.Contains(c.file(), "telegram") || !strings.Contains(c.file(), "type: email") {
		t.Error("only the alerts of the removed channel should be gone:", c.file())
	}
}

func TestChannelThatIsAlsoInAnotherFile(t *testing.T) {
	c := newClient(t, map[string]string{"config.yaml": `alerting: {telegram: {token: t, id: "1"}}`}).login()
	if response := c.expect(200, "GET", "/channels", ""); !strings.Contains(response, `"external":["telegram"]`) {
		t.Error("unexpected channels:", response)
	}
	c.expect(400, "PUT", "/channels/telegram", `{"token":"x","id":"2"}`)
}

func TestTestMonitor(t *testing.T) {
	c := newClient(t, nil).login()
	if response := c.expect(200, "POST", "/monitors/test", monitorJSON("a", "tcp://127.0.0.1:1", "1m")); !strings.Contains(response, `"success":false`) {
		t.Error("unexpected result:", response)
	}
	if strings.Contains(c.file(), "127.0.0.1") {
		t.Error("a test must not save anything")
	}
}
