package handlers_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

// committedDocument is openapi.json at the repo's root, read once and routed.
var committedDocument struct {
	once   sync.Once
	router routers.Router
	err    error
}

// uuidPattern is any UUID's text form. kin-openapi's RFC 4122 pattern refuses
// version 7, which meso mints.
const uuidPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

func documentRouter(t *testing.T) routers.Router {
	t.Helper()
	committedDocument.once.Do(func() {
		openapi3.DefineStringFormatValidator("uuid", openapi3.NewRegexpFormatValidator(uuidPattern))
		document, err := openapi3.NewLoader().LoadFromFile("../../openapi.json")
		if err == nil {
			err = document.Validate(context.Background())
		}
		if err == nil {
			committedDocument.router, err = gorillamux.NewRouter(document)
		}
		committedDocument.err = err
	})
	if committedDocument.err != nil {
		t.Fatalf("openapi.json does not load: %v", committedDocument.err)
	}
	return committedDocument.router
}

// checkAgainstDocument fails t where an exchange that a handler test made
// differs from openapi.json. The route table's rows declare each route's types
// and the handler writes its answer separately, so this is what holds the two
// together. A 2xx answer must carry a status its operation declares, and it
// and its request must match the document. Any other answer must match the
// error body, and its request is not checked, because tests send bad ones on
// purpose.
func checkAgainstDocument(t *testing.T, req *http.Request, body []byte, rr *httptest.ResponseRecorder) {
	t.Helper()
	sent := req.Clone(context.Background())
	sent.Body = io.NopCloser(bytes.NewReader(body))
	route, pathParams, err := documentRouter(t).FindRoute(sent)
	answered := rr.Code >= 200 && rr.Code < 300
	if err != nil {
		if answered {
			t.Errorf("%s %s answered %d, and openapi.json declares no such route: %v", req.Method, req.URL, rr.Code, err)
		}
		return
	}
	options := &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc, MultiError: true}
	request := &openapi3filter.RequestValidationInput{Request: sent, PathParams: pathParams, Route: route, Options: options}
	if answered {
		if route.Operation.Responses.Status(rr.Code) == nil {
			t.Errorf("%s %s answered %d, which openapi.json does not declare for %s", req.Method, req.URL, rr.Code, route.Operation.OperationID)
		}
		if err := openapi3filter.ValidateRequest(context.Background(), request); err != nil {
			t.Errorf("%s %s sent a request that openapi.json refuses: %v", req.Method, req.URL, err)
		}
	}
	answer := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: request,
		Status:                 rr.Code,
		Header:                 rr.Header(),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
	}
	answer.SetBodyBytes(rr.Body.Bytes())
	if err := openapi3filter.ValidateResponse(context.Background(), answer); err != nil {
		t.Errorf("%s %s answered %d with a body that openapi.json refuses: %v", req.Method, req.URL, rr.Code, err)
	}
}
