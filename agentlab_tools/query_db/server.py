"""query_db tool: query a small bundled SQLite (read-only) with a fixed schema.

The bundled DB ships two tables:

    cities(id INTEGER, name TEXT, population INTEGER, country TEXT)
    countries(code TEXT, name TEXT, continent TEXT)

Only SELECT statements are allowed. The DB is opened read-only with a
parameterised query interface (callers supply named params, never raw values
interpolated into SQL).
"""

from __future__ import annotations

import os
import re
import sqlite3
from pathlib import Path
from typing import Any

from pydantic import BaseModel, Field, ValidationError

from agentlab_tools._common.server import ToolServer
from agentlab_tools._common.types import (
    INVALID_PARAMS,
    PERMANENT_TOOL_ERROR,
    JSONRPCError,
    ToolDescriptor,
)


class QueryDBArgs(BaseModel):
    sql: str = Field(..., min_length=1, max_length=4096)
    params: dict[str, Any] = Field(default_factory=dict)
    limit: int = Field(default=100, ge=1, le=10_000)


DESCRIPTOR = ToolDescriptor(
    name="query_db",
    description=(
        "Run a SELECT query against the bundled SQLite (cities, countries). "
        "Use :name placeholders and pass values in `params`. SELECT only."
    ),
    input_schema={
        "type": "object",
        "required": ["sql"],
        "properties": {
            "sql": {"type": "string", "minLength": 1, "maxLength": 4096},
            "params": {"type": "object"},
            "limit": {"type": "integer", "minimum": 1, "maximum": 10_000},
        },
        "additionalProperties": False,
    },
    result_schema={
        "type": "object",
        "required": ["rows", "columns", "row_count"],
        "properties": {
            "rows": {"type": "array", "items": {"type": "object"}},
            "columns": {"type": "array", "items": {"type": "string"}},
            "row_count": {"type": "integer", "minimum": 0},
        },
        "additionalProperties": False,
    },
)


_SELECT_RE = re.compile(r"^\s*select\b", re.IGNORECASE)
_FORBIDDEN_RE = re.compile(r";|--|/\*|\*/", re.IGNORECASE)


def _resolve_db_path() -> Path:
    env = os.environ.get("AGENTLAB_DB_PATH")
    if env:
        return Path(env)
    # Default: alongside the package
    here = Path(__file__).resolve().parent
    return here / "data.db"


def _bootstrap_db(path: Path) -> None:
    """Create the bundled database with seed data if it does not exist."""
    if path.exists():
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(str(path))
    try:
        conn.executescript("""
            CREATE TABLE cities (
                id INTEGER PRIMARY KEY,
                name TEXT NOT NULL,
                population INTEGER NOT NULL,
                country TEXT NOT NULL
            );
            CREATE TABLE countries (
                code TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                continent TEXT NOT NULL
            );
            """)
        conn.executemany(
            "INSERT INTO countries VALUES (?, ?, ?)",
            [
                ("JP", "Japan", "Asia"),
                ("IN", "India", "Asia"),
                ("US", "United States", "North America"),
                ("BR", "Brazil", "South America"),
                ("FR", "France", "Europe"),
                ("NG", "Nigeria", "Africa"),
            ],
        )
        conn.executemany(
            "INSERT INTO cities VALUES (?, ?, ?, ?)",
            [
                (1, "Tokyo", 13_960_000, "JP"),
                (2, "Mumbai", 20_960_000, "IN"),
                (3, "Delhi", 32_065_000, "IN"),
                (4, "New York", 8_335_000, "US"),
                (5, "Sao Paulo", 12_330_000, "BR"),
                (6, "Paris", 2_148_000, "FR"),
                (7, "Lagos", 15_400_000, "NG"),
                (8, "Osaka", 2_691_000, "JP"),
            ],
        )
        conn.commit()
    finally:
        conn.close()


def handle(args: dict[str, Any]) -> dict[str, Any]:
    try:
        parsed = QueryDBArgs(**args)
    except ValidationError as exc:
        raise JSONRPCError(INVALID_PARAMS, "invalid args", exc.errors()) from exc

    sql = parsed.sql.strip()
    if not _SELECT_RE.match(sql):
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "only SELECT queries are allowed")
    if _FORBIDDEN_RE.search(sql):
        raise JSONRPCError(PERMANENT_TOOL_ERROR, "forbidden token in SQL (;, --, /*, */)")

    db_path = _resolve_db_path()
    _bootstrap_db(db_path)
    uri = f"file:{db_path}?mode=ro"
    conn = sqlite3.connect(uri, uri=True)
    try:
        conn.row_factory = sqlite3.Row
        try:
            cursor = conn.execute(sql, parsed.params)
        except sqlite3.Error as exc:
            raise JSONRPCError(PERMANENT_TOOL_ERROR, f"sqlite error: {exc}") from exc

        columns = [d[0] for d in cursor.description] if cursor.description else []
        rows_raw = cursor.fetchmany(parsed.limit)
        rows = [dict(r) for r in rows_raw]
    finally:
        conn.close()

    return {"rows": rows, "columns": columns, "row_count": len(rows)}


def main() -> int:
    return ToolServer(DESCRIPTOR, handle).serve()


if __name__ == "__main__":
    raise SystemExit(main())
