from __future__ import annotations

import os
import subprocess
import sys
from collections.abc import Iterator
from pathlib import Path

import pytest

from tests.py.conftest import ToolHarness


@pytest.fixture
def db_path(tmp_path: Path) -> Iterator[Path]:
    yield tmp_path / "data.db"


def _spawn(db: Path) -> ToolHarness:
    h = ToolHarness.__new__(ToolHarness)
    h._proc = subprocess.Popen(  # noqa: SLF001
        [sys.executable, "-m", "agentlab_tools.query_db.server"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        text=True,
        env={**os.environ, "AGENTLAB_DB_PATH": str(db)},
    )
    h._next_id = 0  # noqa: SLF001
    return h


def test_select_returns_rows(db_path: Path) -> None:
    h = _spawn(db_path)
    try:
        resp = h.call(
            "query_db",
            sql="SELECT name, population FROM cities WHERE name = :n",
            params={"n": "Tokyo"},
        )
        assert resp["result"]["row_count"] == 1
        assert resp["result"]["rows"][0]["population"] == 13_960_000
    finally:
        h.shutdown()


def test_join_query(db_path: Path) -> None:
    h = _spawn(db_path)
    try:
        sql = "SELECT c.name AS city, ct.continent FROM cities c JOIN countries ct ON c.country = ct.code WHERE ct.continent = :ct"
        resp = h.call("query_db", sql=sql, params={"ct": "Asia"})
        names = sorted(r["city"] for r in resp["result"]["rows"])
        assert names == ["Delhi", "Mumbai", "Osaka", "Tokyo"]
    finally:
        h.shutdown()


def test_non_select_rejected(db_path: Path) -> None:
    h = _spawn(db_path)
    try:
        resp = h.call("query_db", sql="DELETE FROM cities")
        assert resp["error"]["code"] == -32002
    finally:
        h.shutdown()


def test_forbidden_token_rejected(db_path: Path) -> None:
    h = _spawn(db_path)
    try:
        resp = h.call("query_db", sql="SELECT * FROM cities; DROP TABLE cities")
        assert resp["error"]["code"] == -32002
    finally:
        h.shutdown()
