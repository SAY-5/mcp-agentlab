# Tracing model

AgentLab records one OpenTelemetry-style span per logical operation. The
emitted shape is compatible with OTLP/JSON for the fields covered here; the
default exporter is in-memory (used in tests and the demo). An OTLP file
exporter writes one JSON span per line to stdout or a file.

## Span tree

```
agent.run
├── agent.step[0]
│   └── agent.step[0].attempt[1]
├── agent.step[1]
│   ├── agent.step[1].attempt[1]   (transient failure)
│   ├── agent.step[1].attempt[2]   (transient failure)
│   └── agent.step[1].attempt[3]   (success)
└── ...
```

The root `agent.run` is opened in `Orchestrator.Run`. Each scripted step
opens an `agent.step[N]` span. Inside the step, one `agent.step[N].attempt[M]`
span is opened per retry attempt.

## Attributes

| Span                              | Attribute            | Type    | Notes                                      |
|-----------------------------------|----------------------|---------|--------------------------------------------|
| `agent.run`                       | `provider`           | string  | e.g. `fake:multi_step_demo`                |
| `agent.run`                       | `max_steps`          | int     | step budget                                |
| `agent.run`                       | `tool_count`         | int     | registered tools                           |
| `agent.step[N]`                   | `tool_name`          | string  | the tool invoked                           |
| `agent.step[N]`                   | `step_idx`           | int     | zero-based                                 |
| `agent.step[N]`                   | `attempts`           | int     | final attempt count                        |
| `agent.step[N]`                   | `success`            | bool    | terminal status                            |
| `agent.step[N]`                   | `final_class`        | string  | `transient` or `permanent` on failure      |
| `agent.step[N].attempt[M]`        | `tool_name`          | string  |                                            |
| `agent.step[N].attempt[M]`        | `attempt`            | int     | one-based                                  |
| `agent.step[N].attempt[M]`        | `class`              | string  | `ok` / `transient` / `permanent`           |
| `agent.step[N].attempt[M]`        | `success`            | bool    |                                            |
| `agent.step[N].attempt[M]`        | `result_bytes`       | int     | size of validated result (success)         |
| `agent.step[N].attempt[M]`        | `result_preview`     | string  | first 256 bytes of result JSON (success)   |
| `agent.step[N].attempt[M]`        | `jsonrpc_code`       | int     | error code (failure)                       |
| `agent.step[N].attempt[M]`        | `jsonrpc_message`    | string  | truncated to 256 chars (failure)           |

## Exporter modes

- `--otel-mode memory` (default): collect in-process; with
  `--trace-out PATH` the orchestrator dumps the buffer to `PATH` as
  newline-delimited JSON when the run finishes.
- `--otel-mode otlp` with `--trace-out PATH` (or stdout): write one JSON
  span per line as it closes. Pipe this to your collector of choice.

## Inspecting a trace

```bash
jq -c 'select(.name | startswith("agent.step[")) | {name, attrs: .attributes}' demo-output/trace.jsonl
```

A real example from the canonical 8-tool demo run lives in
`demo-output/trace.jsonl` after `make demo`.
