"""finish tool: terminate the agent loop with a final answer."""

from __future__ import annotations

from typing import Any

from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    JSONRPCError,
    ToolDescriptor,
)


class FinishArgs(BaseModel):
    answer: str = Field(..., min_length=1)


DESCRIPTOR = ToolDescriptor(
    name="finish",
    description="Terminate the agent loop with a final answer string.",
    input_schema={
        "type": "object",
        "required": ["answer"],
        "properties": {
            "answer": {"type": "string", "minLength": 1},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["answer", "done"],
        "properties": {
            "answer": {"type": "string"},
            "done": {"type": "boolean", "enum": [True]},
        },
        "additionalProperties": False,
    },
)


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = FinishArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc
    return {"answer": parsed.answer, "done": True}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
