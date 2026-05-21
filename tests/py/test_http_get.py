"""http_get uses a fixtures file in CI; live network is never touched."""

from __future__ import annotations

import json
import os
import subprocess
import sys
from collections.abc import Callable, Iterator
from pathlib import Path

import pytest

from tests.py.conftest import ToolHarness


def _spawn_with_fixtures(fixtures_path: Path) -> ToolHarness:
    h = ToolHarness.__new__(ToolHarness)
    h._proc = subprocess.Popen(  # noqa: SLF001
        [sys.executable, "-m", "agentlab_tools.http_get.server"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        text=True,
        env={**os.environ, "AGENTLAB_HTTP_FIXTURES": str(fixtures_path)},
    )
    h._next_id = 0  # noqa: SLF001
    return h


@pytest.fixture
def fixtures_file(tmp_path: Path) -> Iterator[Path]:
    p = tmp_path / "fix.json"
    p.write_text(
        json.dumps(
            {
                "http://x.local/a": {
                    "status": 200,
                    "headers": {"Content-Type": "text/plain"},
                    "body": "hello",
                }
            }
        )
    )
    yield p


def test_http_get_fixture_hit(fixtures_file: Path) -> None:
    h = _spawn_with_fixtures(fixtures_file)
    try:
        resp = h.call("http_get", url="http://x.local/a")
        assert resp["result"]["status"] == 200
        assert resp["result"]["body"] == "hello"
        assert resp["result"]["headers"]["content-type"] == "text/plain"
    finally:
        h.shutdown()


def test_http_get_fixture_miss_is_permanent(fixtures_file: Path) -> None:
    h = _spawn_with_fixtures(fixtures_file)
    try:
        resp = h.call("http_get", url="http://x.local/missing")
        assert resp["error"]["code"] == -32002
    finally:
        h.shutdown()


def test_http_get_invalid_args(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.http_get.server")
    resp = h.call("http_get")  # missing url
    assert resp["error"]["code"] == -32602
