package handlers

import (
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// readQuery reads r's query into a Q: each field takes the parameter its json
// tag names, and an embedded struct's fields are read in its place. Every
// parameter is optional, and a parameter Q declares no field for is ignored.
// The route row names the same Q, so openapi.json declares exactly what the
// handler reads.
func readQuery[Q any](r *http.Request) (Q, error) {
	var query Q
	err := readQueryInto(r.URL.Query(), reflect.ValueOf(&query).Elem())
	return query, err
}

func readQueryInto(values url.Values, target reflect.Value) error {
	for i := range target.NumField() {
		field := target.Type().Field(i)
		if field.Anonymous {
			if err := readQueryInto(values, target.Field(i)); err != nil {
				return err
			}
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if err := readParameter(values, name, target.Field(i)); err != nil {
			return err
		}
	}
	return nil
}

// readParameter reads the parameter name into target, by target's type. A bool
// is a flag, which the parameter's presence sets unless its value is false. A
// *bool is a filter, which is true or false and nil where the parameter is
// absent.
func readParameter(values url.Values, name string, target reflect.Value) error {
	raw := values.Get(name)
	switch target.Interface().(type) {
	case string:
		target.SetString(raw)
		return nil
	case bool:
		target.SetBool(values.Has(name) && raw != "false")
		return nil
	}
	if raw == "" {
		return nil
	}
	switch target.Interface().(type) {
	case *bool:
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("invalid %s %q: want true or false", name, raw)
		}
		target.Set(reflect.ValueOf(&value))
	case *int64:
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid %s %q: want a number", name, raw)
		}
		target.Set(reflect.ValueOf(&value))
	case time.Time:
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return fmt.Errorf("invalid %s %q: want an RFC 3339 instant, such as 2026-10-01T00:00:00-04:00", name, raw)
		}
		target.Set(reflect.ValueOf(value))
	default:
		panic(fmt.Sprintf("readQuery reads no parameter of type %s", target.Type()))
	}
	return nil
}

// MovementsQuery is what GET /api/v1/movements reads from its query.
type MovementsQuery struct {
	// Kind keeps the movements of one movement kind, such as exercise.
	Kind string `json:"kind"`
	// Favorite keeps the favorites where true, and the rest where false.
	Favorite *bool `json:"favorite"`
	// Tag keeps the movements carrying the tag.
	Tag string `json:"tag"`
	// Equipment keeps the movements that use the equipment.
	Equipment string `json:"equipment"`
	// Muscle keeps the movements tagged with the muscle.
	Muscle string `json:"muscle"`
	// Region keeps the movements tagged with a muscle in the region.
	Region string `json:"region"`
	// Search keeps the movements whose name or tags hold every word.
	Search string `json:"search"`
	// LoadMode keeps the movements of one load mode.
	LoadMode string `json:"load_mode"`
}

// RelatedQuery is what DELETE /api/v1/movements/{id}/related/{rid} reads from
// its query.
type RelatedQuery struct {
	// Kind removes only the relationship of that relationship kind, where the
	// two movements hold several.
	Kind string `json:"kind"`
}

// WorkoutsQuery is what GET /api/v1/workouts reads from its query.
type WorkoutsQuery struct {
	// Theme keeps the workouts of one theme.
	Theme string `json:"theme"`
	// Tag keeps the workouts carrying the tag.
	Tag string `json:"tag"`
	// Search keeps the workouts whose name, theme or tags hold every word.
	Search string `json:"search"`
	// Favorite keeps the favorites where true, and the rest where false.
	Favorite *bool `json:"favorite"`
}

// SessionsQuery is what GET /api/v1/sessions reads from its query.
type SessionsQuery struct {
	WindowQuery
	// WorkoutID keeps the sessions started from one workout.
	WorkoutID *int64 `json:"workout_id"`
	// Unfinished keeps the sessions still being logged, which is how the app
	// finds the one to offer resuming.
	Unfinished bool `json:"unfinished"`
}

// MeasurementsQuery is what GET /api/v1/measurements reads from its query.
type MeasurementsQuery struct {
	WindowQuery
	// Metric keeps the readings of the metric with that name.
	Metric string `json:"metric"`
}

// LogQuery is what GET /api/v1/log reads from its query.
type LogQuery struct {
	WindowQuery
	// Tag keeps the entries carrying the tag.
	Tag string `json:"tag"`
}

// CyclesQuery is what GET /api/v1/cycles reads from its query.
type CyclesQuery struct {
	// Status keeps the cycles in one status: planned, active, paused or
	// completed.
	Status string `json:"status"`
	// Search keeps the cycles whose name or goal holds every word.
	Search string `json:"search"`
}

// FeedbackQuery is what GET /api/v1/feedback reads from its query.
type FeedbackQuery struct {
	// Status keeps the feedback in one status: open or done.
	Status string `json:"status"`
	// Search keeps the feedback whose body holds it, in any case.
	Search string `json:"search"`
}
