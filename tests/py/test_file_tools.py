from __future__ import annotations

from collections.abc import Callable
from pathlib import Path

from tests.py.conftest import ToolHarness


def test_file_write_then_read(harness: Callable[[str], ToolHarness], tmp_path: Path) -> None:
    w = harness("agentlab_tools.file_write.server")
    r = harness("agentlab_tools.file_read.server")
    target = tmp_path / "x.txt"

    wresp = w.call("file_write", path=str(target), content="hello, agentlab")
    assert wresp["result"]["bytes_written"] == 15

    rresp = r.call("file_read", path=str(target))
    assert rresp["result"]["content"] == "hello, agentlab"


def test_file_read_missing(harness: Callable[[str], ToolHarness], tmp_path: Path) -> None:
    r = harness("agentlab_tools.file_read.server")
    resp = r.call("file_read", path=str(tmp_path / "nope.txt"))
    assert "error" in resp
    assert resp["error"]["code"] == -32002


def test_file_read_invalid_args(harness: Callable[[str], ToolHarness]) -> None:
    r = harness("agentlab_tools.file_read.server")
    resp = r.call("file_read")  # missing path
    assert "error" in resp
    assert resp["error"]["code"] == -32602


def test_file_write_truncate(harness: Callable[[str], ToolHarness], tmp_path: Path) -> None:
    w = harness("agentlab_tools.file_write.server")
    r = harness("agentlab_tools.file_read.server")
    target = tmp_path / "small.txt"

    w.call("file_write", path=str(target), content="aaaaabbbbbccccc")
    resp = r.call("file_read", path=str(target), max_bytes=5)
    assert resp["result"]["bytes_read"] == 5
    assert resp["result"]["truncated"] is True
