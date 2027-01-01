package watchdog

// This file is not part of upstream Gatus. It adds the duration of the outage to every alert, whatever the provider.

import (
	"fmt"
	"strings"
	"time"

	"github.com/TwiN/gatus/v5/alerting/alert"
	"github.com/TwiN/gatus/v5/alerting/provider"
	"github.com/TwiN/gatus/v5/config/endpoint"
	"github.com/TwiN/gatus/v5/storage"
	"github.com/TwiN/gatus/v5/storage/store"
	"github.com/TwiN/gatus/v5/storage/store/common/paging"
)

// sendWithOutage sends an alert with the duration of the outage in its description.
//
// The description is the only text that every provider includes. It is restored afterwards, because the checksum of the
// alert, which identifies the alert in the storage, depends on it.
func sendWithOutage(alertProvider provider.AlertProvider, ep *endpoint.Endpoint, endpointAlert *alert.Alert, result *endpoint.Result, resolved bool) error {
	if text := describeOutage(ep, endpointAlert, resolved); len(text) > 0 {
		originalDescription := endpointAlert.Description
		defer func() { endpointAlert.Description = originalDescription }()
		if description := endpointAlert.GetDescription(); len(description) > 0 {
			text = description + " - " + text
		}
		endpointAlert.Description = &text
	}
	return alertProvider.Send(ep, endpointAlert, result, resolved)
}

func describeOutage(ep *endpoint.Endpoint, endpointAlert *alert.Alert, resolved bool) string {
	status, err := store.Get().GetEndpointStatusByKey(ep.Key(), paging.NewEndpointStatusParams().WithEvents(1, storage.DefaultMaximumNumberOfEvents))
	if err != nil || status == nil {
		return ""
	}
	// A recovery that was too short to resolve the alert is part of the same outage
	tolerance := time.Duration(endpointAlert.SuccessThreshold)*ep.Interval - ep.Interval/2
	start, end := findOutage(status.Events, tolerance)
	if start.IsZero() {
		return ""
	}
	if !resolved {
		if elapsed := time.Since(start); elapsed >= time.Second {
			return fmt.Sprintf("Down for %s, since %s", formatDuration(elapsed), formatTime(start))
		}
		return "Down since " + formatTime(start)
	}
	if end.IsZero() {
		return ""
	}
	return fmt.Sprintf("Was down for %s, from %s to %s", formatDuration(end.Sub(start)), formatTime(start), formatTime(end))
}

// findOutage returns when the latest outage started and ended. The end is zero if the outage is still ongoing.
// Healthy periods shorter than the tolerance do not end an outage.
func findOutage(events []*endpoint.Event, tolerance time.Duration) (start, end time.Time) {
	var healthySince time.Time
	for _, event := range events {
		switch event.Type {
		case endpoint.EventUnhealthy:
			if start.IsZero() || (!healthySince.IsZero() && event.Timestamp.Sub(healthySince) >= tolerance) {
				start = event.Timestamp
			}
			healthySince = time.Time{}
		case endpoint.EventHealthy:
			healthySince = event.Timestamp
		}
	}
	return start, healthySince
}

func formatTime(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05 MST")
}

func formatDuration(duration time.Duration) string {
	if duration < time.Second {
		return "less than a second"
	}
	seconds := int(duration.Round(time.Second).Seconds())
	var parts []string
	for _, unit := range []struct {
		seconds int
		suffix  string
	}{{86400, "d"}, {3600, "h"}, {60, "min"}, {1, "s"}} {
		if value := seconds / unit.seconds; value > 0 && len(parts) < 2 {
			parts = append(parts, fmt.Sprintf("%d %s", value, unit.suffix))
		} else if len(parts) > 0 {
			break // only consecutive units, e.g. "1 d" rather than "1 d 3 s"
		}
		seconds %= unit.seconds
	}
	return strings.Join(parts, " ")
}
