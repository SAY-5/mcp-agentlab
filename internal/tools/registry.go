// Package tools holds the tool registry and schema cache. Each tool is
// backed by a JSON-RPC stdio server (a Python subprocess); the registry
// owns those subprocesses and routes calls to the right one.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/jsonrpc"
	"github.com/xeipuuv/gojsonschema"
)

// Descriptor mirrors what each tool returns from `tools/list`.
type Descriptor struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	ResultSchema json.RawMessage `json:"resultSchema"`
}

type tool struct {
	server       *jsonrpc.StdioServer
	descriptor   Descriptor
	resultSchema *gojsonschema.Schema
	inputSchema  *gojsonschema.Schema
}

// Registry is the orchestrator's tool map.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]*tool
}

// New builds an empty registry.
func New() *Registry { return &Registry{tools: make(map[string]*tool)} }

// Register adds a tool by spawning its server and running
// initialize + tools/list. It compiles and caches the JSON Schemas.
func (r *Registry) Register(ctx context.Context, name string, argv []string, env []string, timeout time.Duration) error {
	server, err := jsonrpc.SpawnStdio(ctx, argv, env, timeout)
	if err != nil {
		return fmt.Errorf("registry: spawn %s: %w", name, err)
	}
	client := server.Client()

	if _, jerr, err := client.Call(ctx, "initialize", map[string]any{}); err != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: initialize %s: %w", name, err)
	} else if jerr != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: initialize %s: %s", name, jerr.Message)
	}

	rawList, jerr, err := client.Call(ctx, "tools/list", map[string]any{})
	if err != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: tools/list %s: %w", name, err)
	}
	if jerr != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: tools/list %s: %s", name, jerr.Message)
	}
	var listResp struct {
		Tools []Descriptor `json:"tools"`
	}
	if err := json.Unmarshal(rawList, &listResp); err != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: decode tools/list %s: %w", name, err)
	}
	if len(listResp.Tools) != 1 {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: expected 1 tool from %s, got %d", name, len(listResp.Tools))
	}
	desc := listResp.Tools[0]
	if desc.Name != name {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: tool name mismatch: want %s got %s", name, desc.Name)
	}

	inputSchema, err := gojsonschema.NewSchema(gojsonschema.NewBytesLoader(desc.InputSchema))
	if err != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: compile input schema for %s: %w", name, err)
	}
	resultSchema, err := gojsonschema.NewSchema(gojsonschema.NewBytesLoader(desc.ResultSchema))
	if err != nil {
		_ = server.Close(ctx)
		return fmt.Errorf("registry: compile result schema for %s: %w", name, err)
	}

	r.mu.Lock()
	r.tools[name] = &tool{
		server:       server,
		descriptor:   desc,
		resultSchema: resultSchema,
		inputSchema:  inputSchema,
	}
	r.mu.Unlock()
	return nil
}

// Names returns the registered tool names, sorted by registration order
// is not guaranteed; callers wanting a deterministic listing should sort.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.tools))
	for n := range r.tools {
		out = append(out, n)
	}
	return out
}

// Descriptor returns a copy of the descriptor for `name`.
func (r *Registry) Descriptor(name string) (Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	if !ok {
		return Descriptor{}, false
	}
	return t.descriptor, true
}

// SchemaValidationError is returned when the tool result fails its declared
// result schema. It is classified as permanent for retry purposes.
type SchemaValidationError struct {
	Tool   string
	Errors []string
}

func (e *SchemaValidationError) Error() string {
	return fmt.Sprintf("schema validation failed for tool %q: %v", e.Tool, e.Errors)
}

// Call performs one tool invocation: validates arguments, sends tools/call,
// validates the result. The Go-side validation runs on the raw JSON, so we
// never decode result into a typed struct before validating.
func (r *Registry) Call(ctx context.Context, name string, args map[string]any) (json.RawMessage, *jsonrpc.Error, error) {
	r.mu.RLock()
	t, ok := r.tools[name]
	r.mu.RUnlock()
	if !ok {
		return nil, nil, fmt.Errorf("registry: unknown tool %q", name)
	}

	argBytes, err := json.Marshal(args)
	if err != nil {
		return nil, nil, fmt.Errorf("registry: marshal args: %w", err)
	}
	if res, err := t.inputSchema.Validate(gojsonschema.NewBytesLoader(argBytes)); err != nil {
		return nil, nil, fmt.Errorf("registry: input schema validation crashed: %w", err)
	} else if !res.Valid() {
		errs := make([]string, 0, len(res.Errors()))
		for _, e := range res.Errors() {
			errs = append(errs, e.String())
		}
		return nil, nil, &SchemaValidationError{Tool: name, Errors: errs}
	}

	raw, jerr, err := t.server.Client().Call(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return nil, nil, err
	}
	if jerr != nil {
		return nil, jerr, nil
	}

	if res, schErr := t.resultSchema.Validate(gojsonschema.NewBytesLoader(raw)); schErr != nil {
		return nil, nil, fmt.Errorf("registry: result schema validation crashed: %w", schErr)
	} else if !res.Valid() {
		errs := make([]string, 0, len(res.Errors()))
		for _, e := range res.Errors() {
			errs = append(errs, e.String())
		}
		return raw, nil, &SchemaValidationError{Tool: name, Errors: errs}
	}

	return raw, nil, nil
}

// Close tears down every spawned tool server.
func (r *Registry) Close(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var firstErr error
	for _, t := range r.tools {
		if err := t.server.Close(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	r.tools = make(map[string]*tool)
	return firstErr
}
