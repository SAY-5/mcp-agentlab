# Writing a tool server

Every tool server is a tiny Python process. The shared boilerplate lives in
`agentlab_tools/_common/server.py`, so a new tool is usually 30 to 60 lines.

## Skeleton

```python
from typing import Any

from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    PERMANENT_TOOL_ERROR,
    JSONRPCError,
    ToolDescriptor,
)


class Args(BaseModel):
    name: str = Field(..., min_length=1)


DESCRIPTOR = ToolDescriptor(
    name="greet",
    description="Returns a greeting.",
    input_schema={
        "type": "object",
        "required": ["name"],
        "properties": {"name": {"type": "string", "minLength": 1}},
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["greeting"],
        "properties": {"greeting": {"type": "string"}},
        "additionalProperties": False,
    },
)


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = Args(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc
    if parsed.name == "":
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "empty name")
    return {"greeting": f"Hello, {parsed.name}!"}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
```

## Conventions

- One tool per process. The `ToolServer` class enforces that
  `tools/list` returns exactly one descriptor.
- The Pydantic model is for ergonomic Python; the JSON Schema in the
  descriptor is the contract. Keep them aligned.
- `result_schema` is the source of truth that the Go orchestrator
  validates against. If your tool returns a field the schema does not
  list, the orchestrator will reject the response and the step will be
  marked as a permanent failure.
- Use `JSONRPCError(PERMANENT_TOOL_ERROR, ...)` for bad input or
  business-rule violations the caller cannot recover from. Use
  `JSONRPCError(INTERNAL_ERROR, ...)` (or just let an exception bubble) for
  transient conditions the caller should retry.
- stderr is fine for logs; stdout is reserved for protocol bytes.

## Registering the tool

Add an entry to `tasks/agentlab.yaml` (or your own config):

```yaml
tools:
  - name: greet
    cmd: ["python3", "-m", "agentlab_tools.greet.server"]
```

Then reference `greet` from any scripted plan.
