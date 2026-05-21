package provider

import (
	"context"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// FakeProvider reads a scripted plan from a YAML file.
//
// File shape (see tasks/multi_step_demo.yaml):
//
//	name: multi_step_demo
//	steps:
//	  - tool: file_write
//	    arguments:
//	      path: /tmp/agentlab-demo.txt
//	      content: "Hello, world. Today is Tuesday."
//	  - tool: finish
//	    arguments:
//	      answer: "done"
type FakeProvider struct {
	name  string
	plan  []ToolCall
	index int
}

// LoadFakeProvider parses a scripted YAML plan from disk.
func LoadFakeProvider(path string) (*FakeProvider, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("fake provider: read %s: %w", path, err)
	}
	return ParseFakeProvider(data)
}

type planYAML struct {
	Name  string `yaml:"name"`
	Steps []struct {
		Tool      string         `yaml:"tool"`
		Arguments map[string]any `yaml:"arguments"`
	} `yaml:"steps"`
}

// ParseFakeProvider builds a FakeProvider from raw YAML bytes.
func ParseFakeProvider(b []byte) (*FakeProvider, error) {
	var raw planYAML
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("fake provider: parse yaml: %w", err)
	}
	if len(raw.Steps) == 0 {
		return nil, fmt.Errorf("fake provider: empty plan")
	}
	plan := make([]ToolCall, len(raw.Steps))
	for i, s := range raw.Steps {
		if s.Tool == "" {
			return nil, fmt.Errorf("fake provider: step %d: missing tool", i)
		}
		args := s.Arguments
		if args == nil {
			args = map[string]any{}
		}
		plan[i] = ToolCall{Tool: s.Tool, Arguments: normalise(args)}
	}
	name := raw.Name
	if name == "" {
		name = "fake"
	}
	return &FakeProvider{name: name, plan: plan}, nil
}

// Next pops the next call from the scripted plan. History is ignored.
func (f *FakeProvider) Next(_ context.Context, _ []Step) (ToolCall, error) {
	if f.index >= len(f.plan) {
		return ToolCall{}, ErrPlanExhausted
	}
	c := f.plan[f.index]
	f.index++
	return c, nil
}

// Name returns "fake:<plan-name>".
func (f *FakeProvider) Name() string { return "fake:" + f.name }

// Remaining returns the number of unused scripted steps.
func (f *FakeProvider) Remaining() int { return len(f.plan) - f.index }

// normalise converts YAML's map[interface{}]interface{} (only on v2; v3 already
// emits map[string]any, but nested maps still need cleanup) into plain
// map[string]any so JSON marshal works without surprises.
func normalise(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normaliseValue(v)
	}
	return out
}

func normaliseValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return normalise(x)
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, vv := range x {
			out[fmt.Sprint(k)] = normaliseValue(vv)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, vv := range x {
			out[i] = normaliseValue(vv)
		}
		return out
	default:
		return v
	}
}
