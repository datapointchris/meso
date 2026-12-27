package handlers

import (
	"net/http"
	"reflect"
	"time"
)

// routeTypes is what one route reads and answers, by its Go types. A test
// reflects them into openapi.json at the repo's root, which a client such as
// the phone app's is generated from.
type routeTypes struct {
	// operation is the route's operationId. A generated client names the
	// function that calls the route for it.
	operation string
	// summary is one line on what the route does.
	summary string
	// query is a struct declaring each query parameter the handler reads, by
	// its json tag.
	query reflect.Type
	// request is the type of the JSON body the handler decodes.
	request reflect.Type
	// answer is the body that status carries, and nil where the route answers
	// no body.
	answer reflect.Type
	// status is the 2xx status of the route's answer.
	status int
}

// answering is the types of a route that answers A with 200.
func answering[A any](operation, summary string) *routeTypes {
	return &routeTypes{operation: operation, summary: summary, answer: reflect.TypeFor[A](), status: http.StatusOK}
}

// creating is the types of a route that answers A with 201.
func creating[A any](operation, summary string) *routeTypes {
	return &routeTypes{operation: operation, summary: summary, answer: reflect.TypeFor[A](), status: http.StatusCreated}
}

// answeringNothing is the types of a route that answers 204 with no body.
func answeringNothing(operation, summary string) *routeTypes {
	return &routeTypes{operation: operation, summary: summary, status: http.StatusNoContent}
}

// reading names the struct that declares the route's query parameters.
func (t *routeTypes) reading(query reflect.Type) *routeTypes {
	t.query = query
	return t
}

// taking names the type of the JSON body the route decodes.
func (t *routeTypes) taking(request reflect.Type) *routeTypes {
	t.request = request
	return t
}

// The structs below declare each list route's query parameters. Each handler
// reads a parameter by the json tag its field names here, and every parameter
// is optional.

// WindowQuery is the window a dated read keeps, read by readWindow.
type WindowQuery struct {
	// Since is the RFC 3339 instant the window starts at. A row dated on the
	// day it falls on, in its own offset, is inside.
	Since time.Time `json:"since"`
	// Until is the RFC 3339 instant the window ends before, exclusive.
	Until time.Time `json:"until"`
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
