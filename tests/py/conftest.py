"""Shared fixtures for tool-server tests."""

from __future__ import annotations

import contextlib
import json
import subprocess
import sys
from collections.abc import Callable, Iterator
from typing import Any

import pytest


class ToolHarness:
    """Drives a tool server over its stdio JSON-RPC interface."""

    def __init__(self, module: str) -> None:
        self._proc = subprocess.Popen(
            [sys.executable, "-m", module],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            text=True,
        )
        self._next_id = 0

    def _send(self, method: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
        self._next_id += 1
        req = {"jsonrpc": "2.0", "id": self._next_id, "method": method, "params": params or {}}
        assert self._proc.stdin is not None
        self._proc.stdin.write(json.dumps(req) + "\n")
        self._proc.stdin.flush()
        assert self._proc.stdout is not None
        line = self._proc.stdout.readline()
        assert line, f"no response for {method}"
        result: dict[str, Any] = json.loads(line)
        return result

    def initialize(self) -> dict[str, Any]:
        return self._send("initialize")

    def list_tools(self) -> dict[str, Any]:
        return self._send("tools/list")

    def call(self, name: str, **arguments: Any) -> dict[str, Any]:
        return self._send("tools/call", {"name": name, "arguments": arguments})

    def call_raw(self, name: str, arguments: dict[str, Any]) -> dict[str, Any]:
        return self._send("tools/call", {"name": name, "arguments": arguments})

    def shutdown(self) -> None:
        with contextlib.suppress(Exception):
            self._send("shutdown")
        try:
            self._proc.wait(timeout=2)
        except subprocess.TimeoutExpired:
            self._proc.kill()


@pytest.fixture
def harness() -> Iterator[Callable[[str], ToolHarness]]:
    """Returns a factory that spawns harnesses. All spawned procs are torn down at end."""
    spawned: list[ToolHarness] = []

    def make(module: str) -> ToolHarness:
        h = ToolHarness(module)
        spawned.append(h)
        return h

    try:
        yield make
    finally:
        for h in spawned:
            h.shutdown()
