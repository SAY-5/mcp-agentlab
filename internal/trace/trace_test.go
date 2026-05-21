package trace

import (
	"errors"
	"testing"
	"time"
)

func TestSpanTreeShape(t *testing.T) {
	exp := NewInMemoryExporter()
	tr := NewTracer(exp, "trace-x")

	root := tr.Start("root", "", nil)
	time.Sleep(time.Millisecond)
	child := tr.Start("child", root.SpanID(), nil)
	time.Sleep(time.Millisecond)
	grand := tr.Start("grand", child.SpanID(), map[string]any{"k": "v"})
	grand.End()
	child.End()
	root.End()

	spans := exp.Spans()
	if len(spans) != 3 {
		t.Fatalf("got %d spans", len(spans))
	}

	byName := map[string]Span{}
	for _, s := range spans {
		byName[s.Name] = s
	}
	if byName["root"].ParentID != "" {
		t.Fatal("root must have empty parent")
	}
	if byName["child"].ParentID != byName["root"].SpanID {
		t.Fatal("child parent must be root span id")
	}
	if byName["grand"].ParentID != byName["child"].SpanID {
		t.Fatal("grand parent must be child span id")
	}
	if byName["grand"].Attributes["k"] != "v" {
		t.Fatal("attributes lost")
	}
	if byName["root"].DurationMs <= 0 {
		t.Fatal("duration not recorded")
	}
}

func TestSpanError(t *testing.T) {
	exp := NewInMemoryExporter()
	tr := NewTracer(exp, "trace-y")
	s := tr.Start("op", "", nil).SetError(errors.New("boom"))
	s.End()

	spans := exp.Spans()
	if spans[0].Status != "error" || spans[0].Error != "boom" {
		t.Fatalf("got %+v", spans[0])
	}
}
