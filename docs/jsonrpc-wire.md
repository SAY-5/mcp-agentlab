# JSON-RPC 2.0 wire format

This document is the source of truth for the bytes that move between the Go
orchestrator and each Python tool server.

## Transport

- Each tool server is spawned by the orchestrator as a subprocess.
- The orchestrator writes UTF-8 JSON to the child's stdin, one object per line.
- The child writes UTF-8 JSON to its stdout, one object per line.
- stderr is reserved for human-readable logs; the orchestrator ignores it.
- The protocol is request/response: every request gets exactly one response,
  in order. There is no batching, no streaming, no notifications.

## Envelopes

### Request

```json
{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": {"name": "calculate", "arguments": {"expression": "2+3*4"}}}
```

Fields:

| Field     | Type                | Required | Notes                                       |
|-----------|---------------------|----------|---------------------------------------------|
| `jsonrpc` | string              | yes      | Must be `"2.0"`.                            |
| `id`      | int                 | yes      | Monotonic per client.                       |
| `method`  | string              | yes      | One of: see below.                          |
| `params`  | object              | no       | Method-specific; objects only (no arrays).  |

### Response (success)

```json
{"jsonrpc": "2.0", "id": 7, "result": {"value": 14.0, "expression": "2+3*4"}}
```

### Response (error)

```json
{"jsonrpc": "2.0", "id": 7, "error": {"code": -32002, "message": "division by zero"}}
```

`error.data` is optional and tool-specific (e.g. Pydantic's `errors()` array
on `-32602 Invalid params`).

## Methods

| Method        | Params                                              | Result                                        |
|---------------|-----------------------------------------------------|-----------------------------------------------|
| `initialize`  | `{}`                                                | `{"protocolVersion": "0.1.0", "tool": "..."}` |
| `tools/list`  | `{}`                                                | `{"tools": [<descriptor>]}`                   |
| `tools/call`  | `{"name": "...", "arguments": {...}}`               | the tool's declared result shape              |
| `shutdown`    | `{}`                                                | `{"ok": true}` then close stdin               |

A `<descriptor>` looks like:

```json
{
  "name": "calculate",
  "description": "Evaluate an arithmetic expression...",
  "inputSchema":  {"type": "object", "required": ["expression"], "properties": {...}},
  "resultSchema": {"type": "object", "required": ["value", "expression"], "properties": {...}}
}
```

## Error codes

Standard JSON-RPC 2.0:

| Code     | Meaning              |
|----------|----------------------|
| `-32700` | Parse error          |
| `-32600` | Invalid request      |
| `-32601` | Method not found     |
| `-32602` | Invalid params       |
| `-32603` | Internal error       |

AgentLab-specific (reserved server range `-32000..-32099`):

| Code     | Meaning                                                                  |
|----------|--------------------------------------------------------------------------|
| `-32001` | Schema validation error (result did not match declared schema)           |
| `-32002` | Permanent tool error (bad input, not-found, business-rule violation)     |

The retry classifier (see `internal/orchestrator/retry.go`) treats `-32603`
as transient and every other listed code as permanent. Transport errors
(EOF mid-response, broken pipe, etc.) are treated as transient by default.

## End-to-end example

Below is a single tool call against `calculate`, captured verbatim:

```
>>> {"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}
<<< {"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"0.1.0","tool":"calculate"}}
>>> {"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
<<< {"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"calculate", ... }]}}
>>> {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"calculate","arguments":{"expression":"2+3*4"}}}
<<< {"jsonrpc":"2.0","id":3,"result":{"value":14.0,"expression":"2+3*4"}}
>>> {"jsonrpc":"2.0","id":4,"method":"shutdown","params":{}}
<<< {"jsonrpc":"2.0","id":4,"result":{"ok":true}}
```
