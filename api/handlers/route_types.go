package handlers

import (
	"net/http"
	"reflect"
)

// routeTypes is what one route reads and answers, by its Go types. A test
// reflects them into openapi.json at the repo's root, the contract that a
// generated client is built from.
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
