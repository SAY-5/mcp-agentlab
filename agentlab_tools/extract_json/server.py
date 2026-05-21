"""extract_json tool: pull a JSON object out of a string and validate against
a supplied JSON Schema."""

from __future__ import annotations

import json
from typing import Any

import pydantic
from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    PERMANENT_TOOL_ERROR,
    JSONRPCError,
    ToolDescriptor,
)


class ExtractArgs(BaseModel):
    text: str = Field(..., min_length=1)
    schema_: dict[str, Any] = Field(..., alias="schema")

    model_config = pydantic.ConfigDict(populate_by_name=True)


DESCRIPTOR = ToolDescriptor(
    name="extract_json",
    description=(
        "Extract the first JSON object from a string and validate it against "
        "the supplied JSON Schema. Returns the parsed object."
    ),
    input_schema={
        "type": "object",
        "required": ["text", "schema"],
        "properties": {
            "text": {"type": "string", "minLength": 1},
            "schema": {"type": "object"},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["data", "raw"],
        "properties": {
            "data": {"type": "object"},
            "raw": {"type": "string"},
        },
        "additionalProperties": False,
    },
)


def _find_json_object(text: str) -> tuple[str, dict[str, Any]]:
    start = text.find("{")
    if start == -1:
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "no '{' found in text")

    depth = 0
    in_str = False
    escape = False
    for i in range(start, len(text)):
        ch = text[i]
        if in_str:
            if escape:
                escape = False
            elif ch == "\\":
                escape = True
            elif ch == '"':
                in_str = False
            continue
        if ch == '"':
            in_str = True
            continue
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                raw = text[start : i + 1]
                try:
                    parsed = json.loads(raw)
                except json.JSONDecodeError as exc:
                    raise JSONRPCError(PERMANENT_TOOL_ERROR, f"JSON parse error: {exc}") from exc
                if not isinstance(parsed, dict):
                    raise JSONRPCError(PERMANENT_TOOL_ERROR, "extracted JSON is not an object")
                return raw, parsed
    raise JSONRPCError(PERMANENT_TOOL_ERROR, "unterminated JSON object")


def _validate_against_schema(data: dict[str, Any], schema: dict[str, Any]) -> None:
    """Minimal JSON Schema check for type/required/properties.

    We do not pull in jsonschema as a dep; the Go orchestrator already validates
    every tool result. This local check guards against the most common LLM
    output failures (missing fields, wrong type at top level).
    """
    if schema.get("type") and schema["type"] != "object":
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "schema top-level type must be 'object'")
    required = schema.get("required") or []
    if not isinstance(required, list):
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "schema.required must be a list")
    missing = [k for k in required if k not in data]
    if missing:
        raise JSONRPCError(
            PERMANENT_TOOL_ERROR,
            f"missing required fields: {missing}",
        )
    properties = schema.get("properties") or {}
    if not isinstance(properties, dict):
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "schema.properties must be an object")
    type_check: dict[str, type | tuple[type, ...]] = {
        "string": str,
        "integer": int,
        "number": (int, float),
        "boolean": bool,
        "object": dict,
        "array": list,
    }
    for key, prop_schema in properties.items():
        if key not in data:
            continue
        if not isinstance(prop_schema, dict):
            continue
        ptype = prop_schema.get("type")
        if not ptype:
            continue
        expected = type_check.get(ptype)
        if expected is None:
            continue
        # bool is a subclass of int in Python; guard the integer case
        value = data[key]
        if ptype == "integer" and isinstance(value, bool):
            raise JSONRPCError(PERMANENT_TOOL_ERROR, f"field {key!r} expected integer, got bool")
        if not isinstance(value, expected):
            raise JSONRPCError(
                PERMANENT_TOOL_ERROR,
                f"field {key!r} expected {ptype}, got {type(value).__name__}",
            )


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = ExtractArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    raw, data = _find_json_object(parsed.text)
    _validate_against_schema(data, parsed.schema_)
    return {"data": data, "raw": raw}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
