package panel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/TwiN/gatus/v5/alerting"
	"github.com/TwiN/gatus/v5/alerting/alert"
	"github.com/TwiN/gatus/v5/alerting/provider"
	"github.com/TwiN/gatus/v5/config"
	"github.com/TwiN/gatus/v5/config/endpoint"
	"github.com/gofiber/fiber/v2"
	"gopkg.in/yaml.v3"
)

// How the text of a field is stored in the configuration
const (
	kindText    = "text"
	kindNumber  = "number"
	kindList    = "list"    // separated by commas
	kindHeaders = "headers" // one "Name: value" per line
	kindLong    = "long"
)

// field describes a setting of a channel, which is enough for the panel to draw the form. Key is the key that Gatus uses.
type field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Kind        string `json:"kind"`
	Required    bool   `json:"required"`
	Hint        string `json:"hint"`
	Placeholder string `json:"placeholder"`

	// Secret values are never sent to the browser
	Secret bool `json:"secret"`

	// Target is where the secrets are sent to. They have to be entered again if it changes.
	Target bool `json:"-"`
}

// channelType describes an alerting provider of Gatus. Type is both its alert.Type and its key in the configuration.
type channelType struct {
	Type   string  `json:"type"`
	Name   string  `json:"name"`
	Help   string  `json:"help"`
	Fields []field `json:"fields"`
}

func text(key, label, placeholder string) field {
	return field{Key: key, Label: label, Kind: kindText, Required: true, Placeholder: placeholder}
}

func secret(key, label string) field {
	return field{Key: key, Label: label, Kind: kindText, Required: true, Secret: true}
}

func (f field) as(kind string) field       { f.Kind = kind; return f }
func (f field) optional() field            { f.Required = false; return f }
func (f field) target() field              { f.Target = true; return f }
func (f field) withHint(hint string) field { f.Hint = hint; return f }
func webhook(name, help string) channelType {
	return channelType{Type: name, Help: help, Fields: []field{secret("webhook-url", "Webhook URL")}}
}
func (t channelType) named(name string) channelType { t.Name = name; return t }

// channelTypes lists every provider of Gatus, except for the old "teams" one, which Microsoft is retiring
var channelTypes = []channelType{
	{Type: "telegram", Name: "Telegram", Help: "Create a bot with @BotFather in Telegram, then send it any message so that it may write to you.", Fields: []field{
		secret("token", "Bot token"),
		text("id", "Chat ID", "123456789").withHint("@userinfobot tells you yours. The ID of a group starts with a minus."),
	}},
	{Type: "email", Name: "Email", Help: "Sent through your own mail account (SMTP).", Fields: []field{
		text("host", "Mail server", "smtp.example.org").target(),
		text("port", "Port", "587").as(kindNumber),
		text("username", "User name", "").optional().withHint("Empty: the sender address."),
		secret("password", "Password").optional(),
		text("from", "From", "gatus@example.org"),
		text("to", "To", "you@example.org").withHint("Separate several addresses with a comma."),
	}},
	webhook("slack", "Create an app in Slack and turn on incoming webhooks.").named("Slack"),
	webhook("discord", "In Discord, open the settings of the channel, then Integrations, Webhooks.").named("Discord"),
	webhook("teams-workflows", "In Teams, add the workflow that posts to a channel when a webhook request is received.").named("Microsoft Teams"),
	{Type: "pagerduty", Name: "PagerDuty", Help: "Add an Events API v2 integration to your service.", Fields: []field{
		secret("integration-key", "Integration key").withHint("32 characters."),
	}},
	{Type: "twilio", Name: "Twilio (SMS)", Fields: []field{
		text("sid", "Account SID", ""), secret("token", "Auth token"), text("from", "From", "+491701234567"), text("to", "To", "+491701234567"),
	}},
	{Type: "github", Name: "GitHub", Help: "Opens an issue for every outage, and closes it afterwards.", Fields: []field{
		text("repository-url", "Repository", "https://github.com/you/repository").target(),
		secret("token", "Access token").withHint("It needs to read and write issues."),
	}},
	webhook("googlechat", "In Google Chat, open the space, then Apps and integrations, Webhooks.").named("Google Chat"),
	{Type: "mattermost", Name: "Mattermost", Help: "Create an incoming webhook under Integrations.", Fields: []field{
		secret("webhook-url", "Webhook URL"), text("channel", "Channel", "").optional(),
	}},
	{Type: "opsgenie", Name: "Opsgenie", Help: "Atlassian is shutting Opsgenie down in April 2027.", Fields: []field{
		secret("api-key", "API key"), text("priority", "Priority", "P1").optional(),
	}},
	{Type: "gitlab", Name: "GitLab", Help: "Add an HTTP endpoint under Settings, Monitor, Alerts.", Fields: []field{
		text("webhook-url", "Webhook URL", "").target(), secret("authorization-key", "Authorization key"),
	}},
	{Type: "ntfy", Name: "ntfy", Help: "Push messages to your phone, without an account.", Fields: []field{
		text("topic", "Topic", "").withHint("Anyone who knows the topic can read it, so choose a name that is hard to guess."),
		text("url", "Server", "https://ntfy.sh").optional().target(), secret("token", "Access token").optional().withHint("Starts with tk_. Only needed for protected topics."),
	}},
	{Type: "pushover", Name: "Pushover", Fields: []field{secret("application-token", "Application token"), secret("user-key", "User key")}},
	{Type: "gotify", Name: "Gotify", Fields: []field{text("server-url", "Server", "https://gotify.example.org").target(), secret("token", "Application token")}},
	{Type: "signal", Name: "Signal", Help: "Needs your own signal-cli-rest-api server.", Fields: []field{
		text("api-url", "Server", "http://localhost:8080").target(), text("number", "From", "+491701234567"), text("recipients", "To", "+491701234567").as(kindList).withHint("Separate several numbers with a comma."),
	}},
	{Type: "matrix", Name: "Matrix", Fields: []field{
		text("server-url", "Server", "https://matrix-client.matrix.org").optional().target(), secret("access-token", "Access token"), text("internal-room-id", "Internal room ID", "!abc:matrix.org"),
	}},
	{Type: "custom", Name: "Webhook (any service)", Help: "Sends a request to an address of your choice. These words are replaced: [ALERT_TRIGGERED_OR_RESOLVED], [ALERT_DESCRIPTION] (with the duration of the outage), [ENDPOINT_NAME], [ENDPOINT_GROUP], [ENDPOINT_URL] and [RESULT_ERRORS].", Fields: []field{
		text("url", "Address", "https://example.org/hook").target(), text("method", "Method", "POST").optional(),
		text("body", "Body", `{"text": "[ENDPOINT_NAME]: [ALERT_TRIGGERED_OR_RESOLVED]. [ALERT_DESCRIPTION]"}`).as(kindLong).optional(),
		secret("headers", "Headers").as(kindHeaders).optional().withHint("One per line, like Name: value"),
	}},
	{Type: "aws-ses", Name: "Amazon SES", Fields: []field{
		text("access-key-id", "Access key ID", ""), secret("secret-access-key", "Secret access key"), text("region", "Region", "eu-central-1"), text("from", "From", "gatus@example.org"), text("to", "To", "you@example.org"),
	}},
	{Type: "bark", Name: "Bark", Fields: []field{secret("device-key", "Device key"), text("server-url", "Server", "https://api.day.app").optional().target()}},
	{Type: "clickup", Name: "ClickUp", Fields: []field{text("list-id", "List ID", ""), secret("token", "API token")}},
	{Type: "datadog", Name: "Datadog", Fields: []field{secret("api-key", "API key"), text("site", "Site", "datadoghq.eu").optional().target()}},
	{Type: "gitea", Name: "Gitea", Help: "Opens an issue for every outage, and closes it afterwards.", Fields: []field{
		text("repository-url", "Repository", "https://gitea.example.org/you/repository").target(), secret("token", "Access token"),
	}},
	{Type: "homeassistant", Name: "Home Assistant", Fields: []field{text("url", "Server", "http://homeassistant.local:8123").target(), secret("token", "Long-lived access token")}},
	{Type: "ifttt", Name: "IFTTT", Fields: []field{secret("webhook-key", "Webhook key"), text("event-name", "Event name", "")}},
	{Type: "ilert", Name: "ilert", Fields: []field{secret("integration-key", "Integration key")}},
	{Type: "incident-io", Name: "incident.io", Fields: []field{text("url", "Alert source URL", "https://api.incident.io/v2/alert_events/http/...").target(), secret("auth-token", "Token")}},
	{Type: "line", Name: "LINE", Fields: []field{secret("channel-access-token", "Channel access token"), text("user-ids", "User IDs", "").as(kindList).withHint("Separate several with a comma.")}},
	{Type: "messagebird", Name: "MessageBird (SMS)", Fields: []field{secret("access-key", "Access key"), text("originator", "From", ""), text("recipients", "To", "491701234567")}},
	{Type: "n8n", Name: "n8n", Fields: []field{secret("webhook-url", "Webhook URL")}},
	{Type: "newrelic", Name: "New Relic", Fields: []field{secret("insert-key", "Insert key"), text("account-id", "Account ID", ""), text("region", "Region", "EU").optional().target()}},
	{Type: "plivo", Name: "Plivo (SMS)", Fields: []field{text("auth-id", "Auth ID", ""), secret("auth-token", "Auth token"), text("from", "From", "+491701234567"), text("to", "To", "+491701234567").as(kindList)}},
	{Type: "resend", Name: "Resend", Fields: []field{secret("api-key", "API key"), text("from", "From", "gatus@example.org"), text("to", "To", "you@example.org")}},
	webhook("rocketchat", "").named("Rocket.Chat"),
	{Type: "sendgrid", Name: "SendGrid", Fields: []field{secret("api-key", "API key"), text("from", "From", "gatus@example.org"), text("to", "To", "you@example.org")}},
	{Type: "signl4", Name: "SIGNL4", Fields: []field{secret("team-secret", "Team secret")}},
	{Type: "splunk", Name: "Splunk", Fields: []field{text("hec-url", "HTTP Event Collector", "https://splunk.example.org:8088").target(), secret("hec-token", "Token")}},
	webhook("squadcast", "").named("Squadcast"),
	{Type: "vonage", Name: "Vonage (SMS)", Fields: []field{text("api-key", "API key", ""), secret("api-secret", "API secret"), text("from", "From", ""), text("to", "To", "491701234567").as(kindList)}},
	webhook("webex", "").named("Webex"),
	webhook("zapier", "").named("Zapier"),
	{Type: "zulip", Name: "Zulip", Fields: []field{
		text("domain", "Domain", "example.zulipchat.com").target(), text("bot-email", "Email of the bot", ""), secret("bot-api-key", "API key of the bot"), text("channel-id", "Channel ID", ""), text("topic", "Topic", "Gatus").optional(),
	}},
}

func findChannelType(name string) *channelType {
	for i := range channelTypes {
		if channelTypes[i].Type == name {
			return &channelTypes[i]
		}
	}
	return nil
}

// decode converts the text of the form into what belongs in the configuration
func (f field) decode(value string) (any, error) {
	switch f.Kind {
	case kindNumber:
		number, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("%s must be a number", f.Label)
		}
		return number, nil
	case kindList:
		var items []string
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); len(item) > 0 {
				items = append(items, item)
			}
		}
		return items, nil
	case kindHeaders:
		headers := make(map[string]string)
		for _, line := range strings.Split(value, "\n") {
			if len(strings.TrimSpace(line)) == 0 {
				continue
			}
			name, content, found := strings.Cut(line, ":")
			if name = strings.TrimSpace(name); !found || len(name) == 0 {
				return nil, errors.New("write one header per line, like Name: value")
			}
			headers[name] = strings.TrimSpace(content)
		}
		return headers, nil
	}
	return value, nil
}

func (f field) encode(value any) string {
	if items, ok := value.([]any); ok {
		var parts []string
		for _, item := range items {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, ", ")
	}
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// apply returns the settings of the channel with the values of the form. An empty secret means that the saved one is kept,
// and settings that the form doesn't have are left alone.
func (t *channelType) apply(previous map[string]any, values map[string]string) (map[string]any, error) {
	settings := make(map[string]any)
	for key, value := range previous {
		settings[key] = value
	}
	targetChanged, secretKept := false, false
	for _, f := range t.Fields {
		value := strings.TrimSpace(values[f.Key])
		if f.Secret && len(value) == 0 && previous[f.Key] != nil {
			secretKept = true
			continue
		}
		if f.Target && previous != nil && value != f.encode(previous[f.Key]) {
			targetChanged = true
		}
		if len(value) == 0 {
			if f.Required {
				return nil, fmt.Errorf("%s is required", f.Label)
			}
			delete(settings, f.Key)
			continue
		}
		decoded, err := f.decode(value)
		if err != nil {
			return nil, err
		}
		settings[f.Key] = decoded
	}
	// Otherwise, someone with access to the panel could have a saved secret sent to a server of their own
	if targetChanged && secretKept {
		return nil, errors.New("enter the password or token again, because the address has changed")
	}
	return settings, nil
}

// newProvider creates the provider of Gatus for the settings, and makes sure that they are valid
func (t *channelType) newProvider(settings map[string]any) (provider.AlertProvider, error) {
	data, err := yaml.Marshal(map[string]any{t.Type: settings})
	if err != nil {
		return nil, err
	}
	alertingConfig := &alerting.Config{}
	if err = yaml.Unmarshal(data, alertingConfig); err != nil {
		return nil, err
	}
	alertProvider := alertingConfig.GetAlertingProviderByAlertType(alert.Type(t.Type))
	if alertProvider == nil {
		return nil, errUnknownChannel
	}
	return alertProvider, alertProvider.Validate()
}

type channelView struct {
	Values    map[string]string `json:"values"`
	HasSecret map[string]bool   `json:"hasSecret"`
}

func handleListChannels(cfg *config.Config, loaded *File) fiber.Handler {
	return func(c *fiber.Ctx) error {
		file, err := read()
		if err != nil {
			return sendError(c, fiber.StatusInternalServerError, err.Error())
		}
		configured, external := make(map[string]channelView), []string{}
		for _, t := range channelTypes {
			if settings, exists := file.Alerting[t.Type]; exists {
				view := channelView{Values: make(map[string]string), HasSecret: make(map[string]bool)}
				for _, f := range t.Fields {
					if f.Secret {
						view.HasSecret[f.Key] = settings[f.Key] != nil
					} else {
						view.Values[f.Key] = f.encode(settings[f.Key])
					}
				}
				configured[t.Type] = view
			} else if _, managed := loaded.Alerting[t.Type]; !managed && cfg.Alerting != nil && cfg.Alerting.GetAlertingProviderByAlertType(alert.Type(t.Type)) != nil {
				external = append(external, t.Type)
			}
		}
		return c.JSON(fiber.Map{"types": channelTypes, "configured": configured, "external": external})
	}
}

// parseChannel returns the channel of the request with its new settings and its provider
func parseChannel(c *fiber.Ctx, file *File) (t *channelType, settings map[string]any, alertProvider provider.AlertProvider, err error) {
	if t = findChannelType(c.Params("type")); t == nil {
		return nil, nil, nil, errUnknownChannel
	}
	var values map[string]string
	if err = c.BodyParser(&values); err != nil {
		return nil, nil, nil, errors.New("invalid request")
	}
	if settings, err = t.apply(file.Alerting[t.Type], values); err != nil {
		return nil, nil, nil, err
	}
	alertProvider, err = t.newProvider(settings)
	return t, settings, alertProvider, err
}

func handleSaveChannel(c *fiber.Ctx) error {
	return respond(c, update(func(file *File) error {
		t, settings, _, err := parseChannel(c, file)
		if err != nil {
			return err
		}
		if file.Alerting == nil {
			file.Alerting = make(map[string]map[string]any)
		}
		file.Alerting[t.Type] = settings
		return nil
	}))
}

func handleDeleteChannel(c *fiber.Ctx) error {
	return respond(c, update(func(file *File) error {
		if findChannelType(c.Params("type")) == nil {
			return errUnknownChannel
		}
		delete(file.Alerting, c.Params("type"))
		for _, monitor := range file.Endpoints {
			var remaining []*Alert
			for _, monitorAlert := range monitor.Alerts {
				if monitorAlert.Type != c.Params("type") {
					remaining = append(remaining, monitorAlert)
				}
			}
			monitor.Alerts = remaining
		}
		return nil
	}))
}

// handleTestChannel sends a test message with the settings of the request, without saving them
func handleTestChannel(c *fiber.Ctx) error {
	file, err := read()
	if err != nil {
		return respond(c, err)
	}
	t, _, alertProvider, err := parseChannel(c, file)
	if err != nil {
		return respond(c, err)
	}
	description := "This is only a test message from the control panel. Nothing is down."
	ep := &endpoint.Endpoint{Name: "Test message", URL: "https://example.org"}
	testAlert := &alert.Alert{Type: alert.Type(t.Type), Description: &description, FailureThreshold: 1, SuccessThreshold: 1}
	// Some services only react to an outage, and others need the recovery to close it again, so both are sent
	for _, resolved := range []bool{false, true} {
		if err = alertProvider.Send(ep, testAlert, &endpoint.Result{Success: resolved}, resolved); err != nil {
			return respond(c, fmt.Errorf("the message could not be sent: %w", err))
		}
	}
	return c.SendStatus(fiber.StatusNoContent)
}
