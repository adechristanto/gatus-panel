package watchdog

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TwiN/gatus/v5/alerting/alert"
	"github.com/TwiN/gatus/v5/config/endpoint"
	"github.com/TwiN/gatus/v5/storage/store"
)

func TestFindOutage(t *testing.T) {
	origin := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return origin.Add(time.Duration(minutes) * time.Minute) }
	up := func(minutes int) *endpoint.Event {
		return &endpoint.Event{Type: endpoint.EventHealthy, Timestamp: at(minutes)}
	}
	down := func(minutes int) *endpoint.Event {
		return &endpoint.Event{Type: endpoint.EventUnhealthy, Timestamp: at(minutes)}
	}
	start := &endpoint.Event{Type: endpoint.EventStart, Timestamp: at(0)}
	scenarios := []struct {
		name               string
		events             []*endpoint.Event
		expectedStart, end time.Time
	}{
		{name: "no-events"},
		{name: "never-down", events: []*endpoint.Event{start, up(0)}, end: at(0)},
		{name: "ongoing", events: []*endpoint.Event{start, up(0), down(5)}, expectedStart: at(5)},
		{name: "over", events: []*endpoint.Event{start, up(0), down(5), up(12)}, expectedStart: at(5), end: at(12)},
		{name: "latest-of-two", events: []*endpoint.Event{down(5), up(12), down(30), up(31)}, expectedStart: at(30), end: at(31)},
		{name: "short-recovery-is-the-same-outage", events: []*endpoint.Event{down(5), up(12), down(13), up(20)}, expectedStart: at(5), end: at(20)},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			actualStart, actualEnd := findOutage(scenario.events, 90*time.Second)
			if !actualStart.Equal(scenario.expectedStart) || !actualEnd.Equal(scenario.end) {
				t.Errorf("expected %s to %s, got %s to %s", scenario.expectedStart, scenario.end, actualStart, actualEnd)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	for duration, expected := range map[time.Duration]string{
		100 * time.Millisecond:                  "less than a second",
		42 * time.Second:                        "42 s",
		12*time.Minute + 30500*time.Millisecond: "12 min 31 s",
		time.Hour:                               "1 h",
		3725 * time.Second:                      "1 h 2 min",
		24*time.Hour + 3*time.Second:            "1 d",
		50 * time.Hour:                          "2 d 2 h",
	} {
		if actual := formatDuration(duration); actual != expected {
			t.Errorf("%s: expected %q, got %q", duration, expected, actual)
		}
	}
}

type recordingProvider struct {
	description string
	err         error
}

func (p *recordingProvider) Validate() error                                  { return nil }
func (p *recordingProvider) GetDefaultAlert() *alert.Alert                    { return nil }
func (p *recordingProvider) ValidateOverrides(_ string, _ *alert.Alert) error { return nil }
func (p *recordingProvider) Send(_ *endpoint.Endpoint, a *alert.Alert, _ *endpoint.Result, _ bool) error {
	p.description = a.GetDescription()
	a.ResolveKey = "key"
	return p.err
}

func TestSendWithOutage(t *testing.T) {
	defer store.Get().Clear()
	description := "original"
	ep := &endpoint.Endpoint{Name: "outage", Interval: time.Minute}
	endpointAlert := &alert.Alert{Type: alert.TypeTelegram, Description: &description, SuccessThreshold: 1}
	checksum := endpointAlert.Checksum()
	provider := &recordingProvider{err: errors.New("failure")}
	now := time.Now()
	insert := func(success bool, ago time.Duration) {
		_ = store.Get().InsertEndpointResult(ep, &endpoint.Result{Success: success, Timestamp: now.Add(-ago)})
	}
	insert(true, 10*time.Minute)
	insert(false, 5*time.Minute)
	if err := sendWithOutage(provider, ep, endpointAlert, &endpoint.Result{}, false); err == nil {
		t.Error("expected the error of the provider to be returned")
	}
	if !strings.HasPrefix(provider.description, "original - Down for 5 min, since ") {
		t.Errorf("unexpected description: %s", provider.description)
	}
	insert(true, 2*time.Minute)
	_ = sendWithOutage(provider, ep, endpointAlert, &endpoint.Result{}, true)
	if !strings.HasPrefix(provider.description, "original - Was down for 3 min, from ") {
		t.Errorf("unexpected description: %s", provider.description)
	}
	if endpointAlert.Checksum() != checksum {
		t.Error("the alert must be identified by the same checksum after it was sent")
	}
	if endpointAlert.ResolveKey != "key" {
		t.Error("what the provider stores in the alert must be kept")
	}
}
