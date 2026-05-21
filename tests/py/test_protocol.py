"""Protocol-level tests (initialize, tools/list, error envelopes)."""

from __future__ import annotations

from collections.abc import Callable

from tests.py.conftest import ToolHarness


def test_initialize_and_list(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.calculate.server")
    init = h.initialize()
    assert init["result"]["tool"] == "calculate"
    listed = h.list_tools()
    assert listed["result"]["tools"][0]["name"] == "calculate"
    assert "inputSchema" in listed["result"]["tools"][0]
    assert "resultSchema" in listed["result"]["tools"][0]


def test_unknown_method(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.calculate.server")
    resp = h._send("definitely/not/real")  # noqa: SLF001
    assert "error" in resp
    assert resp["error"]["code"] == -32601


def test_wrong_tool_name(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.calculate.server")
    resp = h._send("tools/call", {"name": "summarize", "arguments": {}})  # noqa: SLF001
    assert "error" in resp
    assert resp["error"]["code"] == -32601
