package handlers

import (
	"fmt"
	"net/http"
	"time"
)

// dayLayout is the calendar-date form the repositories bound performed_on,
// measured_on and entry_date by.
const dayLayout = "2006-01-02"

// WindowQuery is the window a dated read keeps.
type WindowQuery struct {
	// Since is the RFC 3339 instant the window starts at. A row dated on the
	// day it falls on, in its own offset, is inside.
	Since time.Time `json:"since"`
	// Until is the RFC 3339 instant the window ends before, exclusive.
	Until time.Time `json:"until"`
}

// readWindow reads r's WindowQuery into the days it keeps, for a route whose
// query is only a window.
func readWindow(r *http.Request) (first, last string, err error) {
	window, err := readQuery[WindowQuery](r)
	if err != nil {
		return "", "", err
	}
	return window.days()
}

// days is the first and last days a dated row may fall on, both inclusive. A row
// carries a day and no zone, so each instant is read as a day in its own offset,
// which is the caller's. until is exclusive, so the last day is the one holding
// the instant just before it. A bound the caller left out stays empty, which the
// repositories read as open.
func (w WindowQuery) days() (first, last string, err error) {
	hasSince, hasUntil := !w.Since.IsZero(), !w.Until.IsZero()
	if hasSince && hasUntil && !w.Since.Before(w.Until) {
		return "", "", fmt.Errorf("since %s is not before until %s, so the window holds nothing",
			w.Since.Format(time.RFC3339Nano), w.Until.Format(time.RFC3339Nano))
	}
	if hasSince {
		first = w.Since.Format(dayLayout)
	}
	if hasUntil {
		last = w.Until.Add(-time.Nanosecond).Format(dayLayout)
	}
	return first, last, nil
}
