// Package trace provides a minimal in-process span model with an OTLP
// adapter. We avoid pulling in the full OTel SDK because the surface we
// need here is tiny and the SDK's dependency graph is large; the JSON span
// schema we emit is compatible with the OTLP/JSON shape for the fields we
// care about (name, kind, attributes, start/end time, status).
//
// The exporter is pluggable. The default `InMemoryExporter` is the only
// thing used in tests. An `OTLPExporter` writes one JSON span per line to
// a file or stdout (configurable via --otel-mode=otlp).
package trace

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

// Span is a single recorded operation.
type Span struct {
	Name       string         `json:"name"`
	TraceID    string         `json:"trace_id"`
	SpanID     string         `json:"span_id"`
	ParentID   string         `json:"parent_id,omitempty"`
	Start      time.Time      `json:"start"`
	End        time.Time      `json:"end"`
	DurationMs float64        `json:"duration_ms"`
	Attributes map[string]any `json:"attributes,omitempty"`
	Status     string         `json:"status"` // "ok" | "error"
	Error      string         `json:"error,omitempty"`
}

// Exporter receives finished spans.
type Exporter interface {
	Export(s Span) error
	// Flush is called before shutdown; exporters can block on it.
	Flush() error
}

// Tracer is the entry point.
type Tracer struct {
	exporter Exporter
	traceID  string
	mu       sync.Mutex
	counter  uint64
}

// NewTracer builds a tracer. `traceID` should be unique per agent run.
func NewTracer(exporter Exporter, traceID string) *Tracer {
	return &Tracer{exporter: exporter, traceID: traceID}
}

// TraceID exposes the current trace id.
func (t *Tracer) TraceID() string { return t.traceID }

// Start opens a span. Call End() (returned closer) to finish it.
func (t *Tracer) Start(name string, parent string, attrs map[string]any) *Builder {
	t.mu.Lock()
	t.counter++
	id := fmt.Sprintf("span-%04d", t.counter)
	t.mu.Unlock()
	if attrs == nil {
		attrs = map[string]any{}
	}
	return &Builder{
		tracer:   t,
		name:     name,
		traceID:  t.traceID,
		spanID:   id,
		parentID: parent,
		start:    time.Now(),
		attrs:    attrs,
		status:   "ok",
	}
}

// Builder accumulates attributes and is finalised by End().
type Builder struct {
	tracer   *Tracer
	name     string
	traceID  string
	spanID   string
	parentID string
	start    time.Time
	attrs    map[string]any
	status   string
	errMsg   string
}

// SetAttr sets a single attribute.
func (b *Builder) SetAttr(k string, v any) *Builder {
	b.attrs[k] = v
	return b
}

// SetError marks the span as errored and records the message.
func (b *Builder) SetError(err error) *Builder {
	if err == nil {
		return b
	}
	b.status = "error"
	b.errMsg = err.Error()
	return b
}

// SpanID returns this span's id (used as parent for child spans).
func (b *Builder) SpanID() string { return b.spanID }

// End finalises and exports the span.
func (b *Builder) End() Span {
	end := time.Now()
	s := Span{
		Name:       b.name,
		TraceID:    b.traceID,
		SpanID:     b.spanID,
		ParentID:   b.parentID,
		Start:      b.start,
		End:        end,
		DurationMs: float64(end.Sub(b.start).Microseconds()) / 1000.0,
		Attributes: b.attrs,
		Status:     b.status,
		Error:      b.errMsg,
	}
	_ = b.tracer.exporter.Export(s)
	return s
}

// InMemoryExporter collects spans for tests and the demo trace dump.
type InMemoryExporter struct {
	mu    sync.Mutex
	spans []Span
}

// NewInMemoryExporter constructs one.
func NewInMemoryExporter() *InMemoryExporter { return &InMemoryExporter{} }

// Export stores the span.
func (e *InMemoryExporter) Export(s Span) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.spans = append(e.spans, s)
	return nil
}

// Flush is a no-op.
func (e *InMemoryExporter) Flush() error { return nil }

// Spans returns a snapshot copy.
func (e *InMemoryExporter) Spans() []Span {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Span, len(e.spans))
	copy(out, e.spans)
	return out
}

// OTLPExporter writes spans as newline-delimited JSON. Useful as a stand-in
// when a real OTLP collector is not running.
type OTLPExporter struct {
	w  io.Writer
	mu sync.Mutex
}

// NewOTLPExporter wraps an io.Writer.
func NewOTLPExporter(w io.Writer) *OTLPExporter { return &OTLPExporter{w: w} }

// Export writes one JSON span per line.
func (e *OTLPExporter) Export(s Span) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = e.w.Write(append(b, '\n'))
	return err
}

// Flush is a no-op (writer flushing is the caller's job).
func (e *OTLPExporter) Flush() error { return nil }
