"""calculate tool: safe arithmetic expression evaluator (no eval)."""

from __future__ import annotations

import math
from typing import Any

from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    PERMANENT_TOOL_ERROR,
    JSONRPCError,
    ToolDescriptor,
)
from agentlab_tools.calculate.parser import ParseError, evaluate


class CalculateArgs(BaseModel):
    expression: str = Field(..., min_length=1, max_length=2048)


DESCRIPTOR = ToolDescriptor(
    name="calculate",
    description=(
        "Evaluate an arithmetic expression. Supports + - * / % ** and parentheses. "
        "No identifiers, no function calls; division by zero is an error."
    ),
    input_schema={
        "type": "object",
        "required": ["expression"],
        "properties": {
            "expression": {"type": "string", "minLength": 1, "maxLength": 2048},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["value", "expression"],
        "properties": {
            "value": {"type": "number"},
            "expression": {"type": "string"},
        },
        "additionalProperties": False,
    },
)


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = CalculateArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    try:
        result = evaluate(parsed.expression)
    except ParseError as exc:
        raise JSONRPCError(PERMANENT_TOOL_ERROR, f"parse error: {exc}") from exc

    if math.isnan(result) or math.isinf(result):
        raise JSONRPCError(PERMANENT_TOOL_ERROR, f"non-finite result: {result}")

    return {"value": result, "expression": parsed.expression}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
