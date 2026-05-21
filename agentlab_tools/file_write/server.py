"""file_write tool: write a UTF-8 text file."""

from __future__ import annotations

from pathlib import Path
from typing import Any

from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    PERMANENT_TOOL_ERROR,
    JSONRPCError,
    ToolDescriptor,
)


class FileWriteArgs(BaseModel):
    path: str = Field(..., min_length=1)
    content: str
    create_parents: bool = False


DESCRIPTOR = ToolDescriptor(
    name="file_write",
    description="Write a UTF-8 text file. Overwrites if it exists.",
    input_schema={
        "type": "object",
        "required": ["path", "content"],
        "properties": {
            "path": {"type": "string", "minLength": 1},
            "content": {"type": "string"},
            "create_parents": {"type": "boolean"},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["path", "bytes_written"],
        "properties": {
            "path": {"type": "string"},
            "bytes_written": {"type": "integer", "minimum": 0},
        },
        "additionalProperties": False,
    },
)


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = FileWriteArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    path = Path(parsed.path)
    if parsed.create_parents:
        path.parent.mkdir(parents=True, exist_ok=True)
    elif not path.parent.exists():
        raise JSONRPCError(
            PERMANENT_TOOL_ERROR,
            f"parent directory does not exist: {path.parent} (set create_parents=true)",
        )

    encoded = parsed.content.encode("utf-8")
    path.write_bytes(encoded)
    return {"path": str(path), "bytes_written": len(encoded)}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
