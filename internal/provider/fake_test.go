package provider

import (
	"context"
	"errors"
	"testing"
)

func TestParseFakeProvider(t *testing.T) {
	yaml := []byte(`
name: t
steps:
  - tool: file_read
    arguments:
      path: /tmp/x
  - tool: finish
    arguments:
      answer: done
`)
	p, err := ParseFakeProvider(yaml)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "fake:t" {
		t.Fatalf("name: %s", p.Name())
	}
	if p.Remaining() != 2 {
		t.Fatalf("remaining: %d", p.Remaining())
	}
	c, err := p.Next(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Tool != "file_read" || c.Arguments["path"] != "/tmp/x" {
		t.Fatalf("got %+v", c)
	}
	c, err = p.Next(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Tool != "finish" {
		t.Fatalf("got %+v", c)
	}
	if _, err := p.Next(context.Background(), nil); !errors.Is(err, ErrPlanExhausted) {
		t.Fatalf("expected exhausted, got %v", err)
	}
}

func TestParseFakeProvider_Empty(t *testing.T) {
	_, err := ParseFakeProvider([]byte(`name: x`))
	if err == nil {
		t.Fatal("expected empty plan error")
	}
}

func TestParseFakeProvider_MissingTool(t *testing.T) {
	_, err := ParseFakeProvider([]byte(`name: x
steps:
  - arguments: {a: 1}
`))
	if err == nil {
		t.Fatal("expected missing-tool error")
	}
}
