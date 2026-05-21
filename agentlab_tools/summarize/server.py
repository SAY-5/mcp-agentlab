"""summarize tool: deterministic, no LLM.

Takes a string and returns the first N sentences. Sentence boundaries are
detected by the regex below; the count is configurable.
"""

from __future__ import annotations

import re
from typing import Any

from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    JSONRPCError,
    ToolDescriptor,
)


class SummarizeArgs(BaseModel):
    text: str = Field(..., min_length=1)
    max_sentences: int = Field(default=3, ge=1, le=20)


DESCRIPTOR = ToolDescriptor(
    name="summarize",
    description=(
        "Deterministic summariser: returns the first N sentences of the input. "
        "Does not call any LLM."
    ),
    input_schema={
        "type": "object",
        "required": ["text"],
        "properties": {
            "text": {"type": "string", "minLength": 1},
            "max_sentences": {"type": "integer", "minimum": 1, "maximum": 20},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["summary", "sentence_count"],
        "properties": {
            "summary": {"type": "string"},
            "sentence_count": {"type": "integer", "minimum": 0},
        },
        "additionalProperties": False,
    },
)


_SENT_RE = re.compile(r"(?<=[.!?])\s+(?=[A-Z0-9])")


def _split_sentences(text: str) -> list[str]:
    text = text.strip()
    if not text:
        return []
    parts = _SENT_RE.split(text)
    return [p.strip() for p in parts if p.strip()]


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = SummarizeArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    sentences = _split_sentences(parsed.text)
    selected = sentences[: parsed.max_sentences]
    summary = " ".join(selected)
    return {"summary": summary, "sentence_count": len(selected)}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
