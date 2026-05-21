"""http_get tool: GET a URL using requests.

In CI, the network is unavailable; the tool reads AGENTLAB_HTTP_FIXTURES env var
(path to a JSON map of url -> {status, body}) and serves responses from it.
A live mode (no fixtures) calls requests.get with a strict timeout.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Any

import requests
from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INTERNAL_ERROR,
    INVALID_PARAMS,
    PERMANENT_TOOL_ERROR,
    JSONRPCError,
    ToolDescriptor,
)


class HTTPGetArgs(BaseModel):
    url: str = Field(..., min_length=1)
    timeout_seconds: float = Field(default=5.0, gt=0, le=60)


DESCRIPTOR = ToolDescriptor(
    name="http_get",
    description="GET a URL. Returns status, headers (lower-cased), and body.",
    input_schema={
        "type": "object",
        "required": ["url"],
        "properties": {
            "url": {"type": "string", "minLength": 1},
            "timeout_seconds": {"type": "number", "exclusiveMinimum": 0, "maximum": 60},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["status", "url", "body"],
        "properties": {
            "status": {"type": "integer", "minimum": 100, "maximum": 599},
            "url": {"type": "string"},
            "body": {"type": "string"},
            "headers": {"type": "object", "additionalProperties": {"type": "string"}},
        },
        "additionalProperties": False,
    },
)


def _load_fixtures() -> dict[str, Any] | None:
    path = os.environ.get("AGENTLAB_HTTP_FIXTURES")
    if not path:
        return None
    fp = Path(path)
    if not fp.exists():
        return None
    try:
        data = json.loads(fp.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        raise JSONRPCError(INTERNAL_ERROR, f"fixtures parse error: {exc}") from exc
    if not isinstance(data, dict):
        raise JSONRPCError(INTERNAL_ERROR, "fixtures must be an object")
    return data


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = HTTPGetArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    fixtures = _load_fixtures()
    if fixtures is not None:
        entry = fixtures.get(parsed.url)
        if entry is None:
            raise JSONRPCError(PERMANENT_TOOL_ERROR, f"no fixture for url: {parsed.url}")
        return {
            "status": int(entry.get("status", 200)),
            "url": parsed.url,
            "body": str(entry.get("body", "")),
            "headers": {k.lower(): str(v) for k, v in (entry.get("headers") or {}).items()},
        }

    try:
        resp = requests.get(parsed.url, timeout=parsed.timeout_seconds)
    except requests.RequestException as exc:
        raise JSONRPCError(INTERNAL_ERROR, f"request failed: {exc}") from exc

    return {
        "status": resp.status_code,
        "url": resp.url,
        "body": resp.text,
        "headers": {k.lower(): v for k, v in resp.headers.items()},
    }


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
