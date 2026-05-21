// Command agentlab runs the agent loop over a configured set of tool
// servers and a scripted plan.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/config"
	"github.com/SAY-5/mcp-agentlab/internal/orchestrator"
	"github.com/SAY-5/mcp-agentlab/internal/provider"
	"github.com/SAY-5/mcp-agentlab/internal/tools"
	"github.com/SAY-5/mcp-agentlab/internal/trace"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		cfgPath   = flag.String("config", "", "path to YAML config (required)")
		traceOut  = flag.String("trace-out", "", "if set, write OTLP-style JSON spans here (one per line)")
		otelMode  = flag.String("otel-mode", "memory", "otel exporter: memory or otlp")
		resultOut = flag.String("result-out", "", "if set, write the run result as JSON here")
		traceID   = flag.String("trace-id", "", "override trace id (default: derived from time)")
	)
	flag.Parse()
	if *cfgPath == "" {
		return fmt.Errorf("--config is required")
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	// Build tracer.
	tid := *traceID
	if tid == "" {
		tid = fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	var exporter trace.Exporter
	memExporter := trace.NewInMemoryExporter()
	switch *otelMode {
	case "memory":
		exporter = memExporter
	case "otlp":
		w := os.Stdout
		if *traceOut != "" {
			f, ferr := os.Create(*traceOut)
			if ferr != nil {
				return fmt.Errorf("trace-out: %w", ferr)
			}
			defer func() { _ = f.Close() }()
			w = f
		}
		exporter = trace.NewOTLPExporter(w)
	default:
		return fmt.Errorf("unknown otel mode: %q", *otelMode)
	}
	tracer := trace.NewTracer(exporter, tid)

	// Register tools.
	registry := tools.New()
	defer func() { _ = registry.Close(context.Background()) }()
	for _, t := range cfg.Tools {
		if err := registry.Register(ctx, t.Name, t.Cmd, t.Env, cfg.Orchestrator.StepTimeout); err != nil {
			return fmt.Errorf("register tool %s: %w", t.Name, err)
		}
	}

	// Discover tools (sorted for the run log).
	names := registry.Names()
	sort.Strings(names)
	fmt.Fprintf(os.Stderr, "registered %d tools: %v\n", len(names), names)

	// Build provider.
	prov, err := provider.LoadFakeProvider(cfg.Task)
	if err != nil {
		return fmt.Errorf("load provider: %w", err)
	}

	orch := orchestrator.New(registry, prov, tracer, cfg.Orchestrator)
	result, runErr := orch.Run(ctx)

	if *resultOut != "" {
		b, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		if err := os.WriteFile(*resultOut, b, 0o644); err != nil {
			return fmt.Errorf("write result: %w", err)
		}
	}

	if *otelMode == "memory" && *traceOut != "" {
		f, err := os.Create(*traceOut)
		if err != nil {
			return fmt.Errorf("trace-out: %w", err)
		}
		defer func() { _ = f.Close() }()
		spans := memExporter.Spans()
		for _, s := range spans {
			b, _ := json.Marshal(s)
			_, _ = f.Write(append(b, '\n'))
		}
	}

	if runErr != nil {
		return runErr
	}

	fmt.Printf("steps=%d final_answer=%q done=%v\n", len(result.Steps), result.FinalAnswer, result.Done)
	return nil
}
