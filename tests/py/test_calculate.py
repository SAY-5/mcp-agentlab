from __future__ import annotations

from collections.abc import Callable

import pytest

from agentlab_tools.calculate.parser import ParseError, evaluate
from tests.py.conftest import ToolHarness


@pytest.mark.parametrize(
    ("expr", "expected"),
    [
        ("1+1", 2.0),
        ("2+3*4", 14.0),
        ("(2+3)*4", 20.0),
        ("10 / 4", 2.5),
        ("10 % 3", 1.0),
        ("2 ** 10", 1024.0),
        ("2 ** 3 ** 2", 512.0),  # right-assoc
        ("-2 + 3", 1.0),
        ("--3", 3.0),
        ("1.5e2", 150.0),
    ],
)
def test_evaluate(expr: str, expected: float) -> None:
    assert evaluate(expr) == expected


@pytest.mark.parametrize(
    "expr",
    ["1/0", "5 %% 2", "(1+2", "abc", "", "1 + )", "1 ** *"],
)
def test_evaluate_errors(expr: str) -> None:
    with pytest.raises(ParseError):
        evaluate(expr)


def test_calculate_over_protocol(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.calculate.server")
    resp = h.call("calculate", expression="2 + 3 * 4")
    assert resp["result"]["value"] == 14.0


def test_calculate_div_by_zero_is_permanent(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.calculate.server")
    resp = h.call("calculate", expression="1/0")
    assert "error" in resp
    assert resp["error"]["code"] == -32002
