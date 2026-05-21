"""Reusable JSON-RPC 2.0 stdio server base.

Wire format: one JSON object per line on stdin (request) and stdout (response).
Stderr is reserved for log lines and is ignored by the orchestrator.

Supported methods: initialize, tools/list, tools/call, shutdown.
"""

from __future__ import annotations

import json
import sys
from collections.abc import Callable
from typing import Any, TextIO

from agentlab_tools._common.types import (
    INTERNAL_ERROR,
    INVALID_PARAMS,
    INVALID_REQUEST,
    METHOD_NOT_FOUND,
    PARSE_ERROR,
    JSONRPCError,
    ToolDescriptor,
)

Handler = Callable[[dict[str, Any]], dict[str, Any]]


class ToolServer:
    """One process, one tool. (Each Python server in this repo hosts a single tool.)"""

    PROTOCOL_VERSION = "0.1.0"

    def __init__(self, descriptor: ToolDescriptor, handler: Handler) -> None:
        self.descriptor = descriptor
        self.handler = handler
        self._shutdown = False

    def serve(self, stdin: TextIO | None = None, stdout: TextIO | None = None) -> int:
        stdin = stdin or sys.stdin
        stdout = stdout or sys.stdout
        for line in stdin:
            line = line.strip()
            if not line:
                continue
            response = self._handle_line(line)
            if response is not None:
                stdout.write(json.dumps(response, separators=(",", ":")) + "\n")
                stdout.flush()
            if self._shutdown:
                return 0
        return 0

    def _handle_line(self, line: str) -> dict[str, Any] | None:
        try:
            req = json.loads(line)
        except json.JSONDecodeError as exc:
            return self._err(None, PARSE_ERROR, f"parse error: {exc}")

        if not isinstance(req, dict):
            return self._err(None, INVALID_REQUEST, "request must be an object")
        if req.get("jsonrpc") != "2.0":
            return self._err(req.get("id"), INVALID_REQUEST, "jsonrpc must be '2.0'")

        req_id = req.get("id")
        method = req.get("method")
        params = req.get("params") or {}

        if not isinstance(method, str):
            return self._err(req_id, INVALID_REQUEST, "method must be a string")

        try:
            result = self._dispatch(method, params)
        except JSONRPCError as exc:
            return {"jsonrpc": "2.0", "id": req_id, "error": exc.to_dict()}
        except Exception as exc:  # noqa: BLE001 : last-resort
            return self._err(req_id, INTERNAL_ERROR, f"unhandled: {type(exc).__name__}: {exc}")

        return {"jsonrpc": "2.0", "id": req_id, "result": result}

    def _dispatch(self, method: str, params: dict[str, Any]) -> dict[str, Any]:
        if method == "initialize":
            return {"protocolVersion": self.PROTOCOL_VERSION, "tool": self.descriptor.name}
        if method == "tools/list":
            return {"tools": [self.descriptor.to_dict()]}
        if method == "tools/call":
            name = params.get("name")
            if name != self.descriptor.name:
                raise JSONRPCError(
                    METHOD_NOT_FOUND,
                    f"tool not found: {name!r} (this server hosts {self.descriptor.name!r})",
                )
            arguments = params.get("arguments") or {}
            if not isinstance(arguments, dict):
                raise JSONRPCError(INVALID_PARAMS, "arguments must be an object")
            return self.handler(arguments)
        if method == "shutdown":
            self._shutdown = True
            return {"ok": True}
        raise JSONRPCError(METHOD_NOT_FOUND, f"unknown method: {method!r}")

    @staticmethod
    def _err(req_id: Any, code: int, message: str) -> dict[str, Any]:
        return {"jsonrpc": "2.0", "id": req_id, "error": {"code": code, "message": message}}
