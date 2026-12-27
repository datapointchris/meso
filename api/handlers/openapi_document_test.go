package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/datapointchris/goapiauth"
	"github.com/google/uuid"
	"github.com/invopop/jsonschema"
)

// openAPIDocumentEnv names a file that TestOpenAPIDocumentIsCurrent writes the
// document to, rather than comparing openapi.json with it. tools/write-api-spec
// sets it.
const openAPIDocumentEnv = "MESO_OPENAPI_DOCUMENT_OUT"

// openAPIDocumentFile is where the document is committed, at the repo's root.
const openAPIDocumentFile = "../../openapi.json"

// openapi.json is what the route table's types reflect to, so a route's answer
// and a client generated from the document never disagree.
func TestOpenAPIDocumentIsCurrent(t *testing.T) {
	document, err := openAPIDocument()
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv(openAPIDocumentEnv); out != "" {
		if err := os.WriteFile(out, document, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	committed, err := os.ReadFile(openAPIDocumentFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(committed, document) {
		t.Errorf("openapi.json differs from what the route table's types reflect to. Run `task api-spec-write` and commit what it writes.")
	}
}

// Each route names an operation once, so a generated client's functions do not
// collide.
func TestEachRouteNamesItsOwnOperation(t *testing.T) {
	seen := map[string]string{}
	for _, route := range routeTable(nil) {
		pattern := route.method + " " + route.path
		if route.types == nil || route.types.operation == "" || route.types.summary == "" {
			t.Errorf("%s names no types, operation or summary", pattern)
			continue
		}
		if held, ok := seen[route.types.operation]; ok {
			t.Errorf("%s and %s both name the operation %s", held, pattern, route.types.operation)
		}
		seen[route.types.operation] = pattern
	}
}

// schemaComponents reflects each type the routes name into one set of named
// schemas, as components/schemas holds them.
type schemaComponents struct {
	// answers reflects what a route writes. Every field encoding/json writes is
	// required, and each object stays open, so a client built today reads an
	// answer that gains a field later.
	answers *jsonschema.Reflector
	// requests reflects what a handler decodes. No field is required, because
	// decodeJSON leaves a missing one at its zero, and no other field is
	// allowed, because decodeJSON refuses one with a 422.
	requests *jsonschema.Reflector
	schemas  map[string]*jsonschema.Schema
	// named is the type each schema name was reflected from, so two types under
	// one name fail.
	named map[string]reflect.Type
	errs  []error
}

// newSchemaComponents reflects with the comments of the packages in each of
// dirs, each relative to the handlers package's own.
func newSchemaComponents(dirs []string) (*schemaComponents, error) {
	c := &schemaComponents{schemas: map[string]*jsonschema.Schema{}, named: map[string]reflect.Type{}}
	c.answers = &jsonschema.Reflector{Namer: c.name, Mapper: mapType, AllowAdditionalProperties: true}
	c.requests = &jsonschema.Reflector{Namer: c.name, Mapper: mapType, RequiredFromJSONSchemaTags: true}
	for _, dir := range dirs {
		if err := c.answers.AddGoComments(handlersPackage, dir, jsonschema.WithFullComment()); err != nil {
			return nil, err
		}
	}
	for key, comment := range c.answers.CommentMap {
		c.answers.CommentMap[key] = unwrapLines(comment)
	}
	c.requests.CommentMap = c.answers.CommentMap
	return c, nil
}

// unwrapLines joins the lines a Go comment wraps at its width, keeping the
// blank line between paragraphs.
func unwrapLines(comment string) string {
	paragraphs := strings.Split(comment, "\n\n")
	for i, paragraph := range paragraphs {
		paragraphs[i] = strings.Join(strings.Fields(paragraph), " ")
	}
	return strings.Join(paragraphs, "\n\n")
}

// mapType is the schema of each type encoding/json writes other than as its Go
// shape.
func mapType(t reflect.Type) *jsonschema.Schema {
	if t == reflect.TypeFor[uuid.UUID]() {
		return &jsonschema.Schema{Type: "string", Format: "uuid"}
	}
	return nil
}

// handlersPackage is the handlers' import path, which each comment directory is
// relative to.
var handlersPackage = reflect.TypeFor[route]().PkgPath()

// commentDirs is the directory of each meso package that declares a type the
// routes reflect, query structs included, so each type's comments become its
// descriptions.
func commentDirs() ([]string, error) {
	components, err := newSchemaComponents(nil)
	if err != nil {
		return nil, err
	}
	packages := map[string]bool{handlersPackage: true}
	for _, route := range documentedRoutes() {
		operation(route, components)
	}
	for _, t := range components.named {
		packages[t.PkgPath()] = true
	}
	module := path.Dir(handlersPackage)
	var dirs []string
	for pkg := range packages {
		if pkg == handlersPackage {
			dirs = append(dirs, ".")
		} else if within, ok := strings.CutPrefix(pkg, module+"/"); ok {
			dirs = append(dirs, "../"+within)
		}
	}
	slices.Sort(dirs)
	return dirs, nil
}

// name is t's schema name, which is its Go name.
func (c *schemaComponents) name(t reflect.Type) string {
	name := t.Name()
	if name == "" || t.Kind() != reflect.Struct {
		return name
	}
	if held, ok := c.named[name]; ok && held != t {
		c.errs = append(c.errs, fmt.Errorf("%s and %s both reflect to the schema %s: rename one", held, t, name))
	}
	c.named[name] = t
	return name
}

// schema is t's schema as reflector reflects it, referring to the named schemas
// it reflected.
func (c *schemaComponents) schema(reflector *jsonschema.Reflector, t reflect.Type) *jsonschema.Schema {
	root := reflector.ReflectFromType(t)
	for name, schema := range root.Definitions {
		if held, ok := c.schemas[name]; ok && !sameSchema(held, schema) {
			c.errs = append(c.errs, fmt.Errorf("the schema %s reflects two ways, so one type is both a request and an answer", name))
		}
		c.schemas[name] = schema
	}
	root.Definitions, root.Version, root.ID = nil, "", ""
	return root
}

func sameSchema(a, b *jsonschema.Schema) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}

// markNullable lets each property that Go writes as null hold null: a pointer or
// interface field without omitempty or omitzero. Every answer's slices are made
// non-nil in the repositories, so a slice stays an array.
func (c *schemaComponents) markNullable() {
	for name, t := range c.named {
		schema := c.schemas[name]
		if schema == nil || schema.Properties == nil {
			continue
		}
		for property, field := range jsonFields(t) {
			if !nullable(field) {
				continue
			}
			held, ok := schema.Properties.Get(property)
			if !ok || held.Type == "null" || len(held.AnyOf) > 0 || (held.Ref == "" && held.Type == "" && held.OneOf == nil) {
				continue
			}
			wrapper := &jsonschema.Schema{AnyOf: []*jsonschema.Schema{held, {Type: "null"}}, Description: held.Description}
			held.Description = ""
			schema.Properties.Set(property, wrapper)
		}
	}
}

// jsonFields is each field encoding/json writes for t, by its name in JSON,
// with the fields of an embedded struct that names no property raised into t.
func jsonFields(t reflect.Type) map[string]reflect.StructField {
	fields := map[string]reflect.StructField{}
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" || (!field.IsExported() && !field.Anonymous) {
			continue
		}
		if field.Anonymous && name == "" && field.Type.Kind() == reflect.Struct {
			for raised, inner := range jsonFields(field.Type) {
				if _, shadowed := fields[raised]; !shadowed {
					fields[raised] = inner
				}
			}
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields[name] = field
	}
	return fields
}

// nullable reports whether encoding/json writes field as null where it holds
// its zero value.
func nullable(field reflect.StructField) bool {
	_, options, _ := strings.Cut(field.Tag.Get("json"), ",")
	for option := range strings.SplitSeq(options, ",") {
		if option == "omitempty" || option == "omitzero" {
			return false
		}
	}
	kind := field.Type.Kind()
	return kind == reflect.Pointer || kind == reflect.Interface
}

// patternVariable is one {name} segment of a route's path.
var patternVariable = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

// uuidKeyedResources are the resources whose {id} is a UUID, as
// parseSessionID, parseLogID and parseFeedbackID read it. Every other id is an
// integer, as parseID reads it, and {name} is a metric's name. A resource left
// off this list, or put on it wrongly, fails checkAgainstDocument in the first
// handler test that the route answers with a 2xx.
var uuidKeyedResources = []string{"/api/v1/sessions/{id}", "/api/v1/log/{id}", "/api/v1/feedback/{id}"}

// pathParameterSchema is the schema of the path variable name in path.
func pathParameterSchema(path, name string) map[string]any {
	switch {
	case name == "name":
		return map[string]any{"type": "string"}
	case name == "id" && slices.ContainsFunc(uuidKeyedResources, func(prefix string) bool { return strings.HasPrefix(path, prefix) }):
		return map[string]any{"type": "string", "format": "uuid"}
	}
	return map[string]any{"type": "integer", "format": "int64"}
}

// documentPath is a route's path as OpenAPI names it: ServeMux's {$}, which
// matches the path's end, is dropped.
func documentPath(r route) string {
	return strings.TrimSuffix(r.path, "{$}")
}

// documentedRoutes is every route of the table, in the order of its path, then
// its method.
func documentedRoutes() []route {
	routes := routeTable(nil)
	slices.SortFunc(routes, func(a, b route) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return strings.Compare(a.method, b.method)
	})
	return routes
}

// protectedResourceOperation is the RFC 9728 document NewRouter serves at
// goapiauth.ProtectedResourcePath, which a client reads before it holds a token
// to learn which identity provider issues one. goapiauth declares its shape in
// an unexported type, so the schema is written here.
func protectedResourceOperation() map[string]any {
	return map[string]any{
		"operationId": "readProtectedResourceMetadata",
		"summary":     "Read which identity provider issues the tokens this API accepts",
		"security":    []any{},
		"responses": map[string]any{
			"200": map[string]any{
				"description": "The RFC 9728 protected resource metadata",
				"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
					"type":     "object",
					"required": []string{"resource", "authorization_servers"},
					"properties": map[string]any{
						"resource":              map[string]any{"type": "string", "description": "The API's URL, which a client checks against the URL it read the document for."},
						"authorization_servers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The issuer of the tokens the API accepts."},
					},
				}}},
			},
		},
	}
}

// openAPIDocument is the OpenAPI 3.1 document of every route.
func openAPIDocument() ([]byte, error) {
	dirs, err := commentDirs()
	if err != nil {
		return nil, err
	}
	components, err := newSchemaComponents(dirs)
	if err != nil {
		return nil, err
	}
	paths := map[string]map[string]any{
		goapiauth.ProtectedResourcePath: {"get": protectedResourceOperation()},
	}
	for _, route := range documentedRoutes() {
		if paths[documentPath(route)] == nil {
			paths[documentPath(route)] = map[string]any{}
		}
		paths[documentPath(route)][strings.ToLower(route.method)] = operation(route, components)
	}
	components.schema(components.answers, reflect.TypeFor[ErrorResponse]())
	components.markNullable()
	if len(components.errs) > 0 {
		return nil, fmt.Errorf("the route table's types do not reflect: %w", errors.Join(components.errs...))
	}
	document := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   "meso",
			"version": "1",
			"description": "meso's API: the movement library, and the workouts, cycles, sessions, measurements and journal built from it. " +
				"A person's bearer token reaches every route, and a route marked for the admin group answers 403 to anyone outside it. " +
				"A service's token reaches only the routes its scopes list. " +
				"A client reads " + goapiauth.ProtectedResourcePath + " before it holds a token, to learn which identity provider issues one.",
		},
		"paths": paths,
		"components": map[string]any{
			"schemas":         components.schemas,
			"securitySchemes": map[string]any{"bearer": map[string]any{"type": "http", "scheme": "bearer"}},
		},
		"security": []any{map[string]any{"bearer": []string{}}},
	}
	body, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	body = bytes.ReplaceAll(body, []byte(`"#/$defs/`), []byte(`"#/components/schemas/`))
	return append(body, '\n'), nil
}

// operation is r as one OpenAPI operation: its parameters, its body and its
// answers.
func operation(r route, components *schemaComponents) map[string]any {
	types := r.types
	op := map[string]any{"operationId": types.operation, "summary": types.summary}
	var parameters []any
	for _, match := range patternVariable.FindAllStringSubmatch(r.path, -1) {
		parameters = append(parameters, map[string]any{
			"name": match[1], "in": "path", "required": true, "schema": pathParameterSchema(r.path, match[1]),
		})
	}
	if types.query != nil {
		parameters = append(parameters, queryParametersOf(types.query, components.answers.CommentMap)...)
	}
	if len(parameters) > 0 {
		op["parameters"] = parameters
	}
	if types.request != nil {
		op["requestBody"] = map[string]any{
			"required": true,
			"content":  map[string]any{"application/json": map[string]any{"schema": components.schema(components.requests, types.request)}},
		}
	}
	answer := map[string]any{"description": types.summary}
	if types.answer != nil {
		answer["content"] = map[string]any{"application/json": map[string]any{"schema": components.schema(components.answers, types.answer)}}
	}
	op["responses"] = map[string]any{
		strconv.Itoa(types.status): answer,
		"default": map[string]any{
			"description": "The error every answer other than a 2xx carries",
			"content":     map[string]any{"application/json": map[string]any{"schema": &jsonschema.Schema{Ref: "#/$defs/ErrorResponse"}}},
		},
	}
	return op
}

// declaredParameter is one query parameter, and the struct that declares it.
type declaredParameter struct {
	name     string
	field    reflect.StructField
	declared reflect.Type
}

// queryParameters is each field of query that names a parameter, with the
// fields of an embedded struct in its place.
func queryParameters(query reflect.Type) []declaredParameter {
	var parameters []declaredParameter
	for field := range query.Fields() {
		if field.Anonymous {
			parameters = append(parameters, queryParameters(field.Type)...)
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		parameters = append(parameters, declaredParameter{name: name, field: field, declared: query})
	}
	return parameters
}

// queryParametersOf is each query parameter that query declares, every one
// optional, as readQuery reads it. A bool is a flag, which readQuery sets on
// the parameter's presence, so it may carry no value.
func queryParametersOf(query reflect.Type, comments map[string]string) []any {
	var parameters []any
	for _, declared := range queryParameters(query) {
		parameter := map[string]any{"name": declared.name, "in": "query", "schema": querySchema(declared.field.Type)}
		if comment := comments[declared.declared.PkgPath()+"."+declared.declared.Name()+"."+declared.field.Name]; comment != "" {
			parameter["description"] = comment
		}
		if declared.field.Type.Kind() == reflect.Bool {
			parameter["allowEmptyValue"] = true
		}
		parameters = append(parameters, parameter)
	}
	return parameters
}

// querySchema is the schema of one query parameter of type t.
func querySchema(t reflect.Type) map[string]any {
	switch {
	case t.Kind() == reflect.Pointer:
		return querySchema(t.Elem())
	case t == reflect.TypeFor[time.Time]():
		return map[string]any{"type": "string", "format": "date-time"}
	case t.Kind() == reflect.Bool:
		return map[string]any{"type": "boolean"}
	case t.Kind() == reflect.Int64:
		return map[string]any{"type": "integer", "format": "int64"}
	}
	return map[string]any{"type": "string"}
}
