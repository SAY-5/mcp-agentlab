"""file_read tool: read a UTF-8 text file."""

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


class FileReadArgs(BaseModel):
    path: str = Field(..., min_length=1)
    max_bytes: int = Field(default=1_048_576, ge=1, le=10_485_760)


DESCRIPTOR = ToolDescriptor(
    name="file_read",
    description="Read a UTF-8 text file. Returns content as a string.",
    input_schema={
        "type": "object",
        "required": ["path"],
        "properties": {
            "path": {"type": "string", "minLength": 1},
            "max_bytes": {"type": "integer", "minimum": 1, "maximum": 10_485_760},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["content", "bytes_read", "path"],
        "properties": {
            "content": {"type": "string"},
            "bytes_read": {"type": "integer", "minimum": 0},
            "path": {"type": "string"},
            "truncated": {"type": "boolean"},
        },
        "additionalProperties": False,
    },
)


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = FileReadArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    path = Path(parsed.path)
    if not path.exists():
        raise JSONRPCError(PERMANENT_TOOL_ERROR, f"file not found: {parsed.path}")
    if not path.is_file():
        raise JSONRPCError(PERMANENT_TOOL_ERROR, f"not a regular file: {parsed.path}")

    raw = path.read_bytes()
    truncated = False
    if len(raw) > parsed.max_bytes:
        raw = raw[: parsed.max_bytes]
        truncated = True
    try:
        content = raw.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise JSONRPCError(PERMANENT_TOOL_ERROR, f"file is not valid UTF-8: {exc}") from exc

    return {
        "content": content,
        "bytes_read": len(raw),
        "path": str(path),
        "truncated": truncated,
    }


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
