# How AgentLab differs from the Model Context Protocol

AgentLab is **MCP-style, not MCP-compliant.** The wire format borrows
JSON-RPC 2.0 over stdio and the `tools/list` + `tools/call` method names
from MCP, but the goals are narrower: this repo studies the orchestrator
side of an agent loop, not the protocol catalogue.

## What lines up

| Concept                               | MCP                                                     | AgentLab                                          |
|---------------------------------------|---------------------------------------------------------|---------------------------------------------------|
| Wire format                           | JSON-RPC 2.0                                            | JSON-RPC 2.0                                      |
| Default transport                     | stdio (newline-delimited JSON) or Streamable HTTP       | stdio only (this repo)                            |
| Tool discovery                        | `tools/list` returns `[{name, description, inputSchema}]` | `tools/list` returns `[{name, description, inputSchema, resultSchema}]` |
| Tool invocation                       | `tools/call` with `{name, arguments}`                   | `tools/call` with `{name, arguments}`             |
| Initialization                        | `initialize` with protocol/version negotiation          | `initialize` (no negotiation; fixed `0.1.0`)      |
| Standard error codes                  | `-32700..-32603` from JSON-RPC 2.0                      | Same                                              |
| Server-defined error code range       | `-32000..-32099`                                        | Uses `-32001` (schema), `-32002` (permanent)      |

## Where AgentLab deviates

1. **`resultSchema` is mandatory.** Every tool declares the JSON Schema its
   `result` will conform to. The orchestrator validates every response
   against this schema before accepting it. Real MCP allows free-form
   structured content; the orchestrator-side validation in AgentLab is the
   feature being studied.
2. **One tool per process.** Each Python server in this repo hosts a single
   tool. Real MCP servers can multiplex many tools per process. The
   one-tool-per-process model trades a bit of memory for clearer fault
   isolation and simpler tracing.
3. **No notifications, batching, progress, sampling, or roots.** AgentLab is
   strictly request/response. The fancier MCP features are out of scope.
4. **No content blocks.** MCP wraps tool results in `{content: [...]}` with
   typed blocks (text, image, resource). AgentLab returns the typed object
   directly: `result` is the shape declared by `resultSchema`.
5. **No capability negotiation.** Every server claims the same fixed set of
   methods (`initialize`, `tools/list`, `tools/call`, `shutdown`).
6. **No resources/prompts/sampling primitives.** These are out of scope.
7. **No transport security.** Subprocess trust model: if you spawn a
   tool server, you trust it. Real MCP supports authenticated transports.

## Could AgentLab speak to a real MCP server?

For simple read-only tools with the right schema shape, yes; for anything
using content blocks or capability negotiation, no. Bridging would mean
wrapping result `content[0].text` into the declared `resultSchema` and
faking the `initialized` notification. This repo does not ship that bridge
(it would distract from the orchestrator focus). If you need a real MCP
client, the canonical SDKs at https://modelcontextprotocol.io/ are the
right tool.
