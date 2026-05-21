from __future__ import annotations

from collections.abc import Callable

from tests.py.conftest import ToolHarness


def test_summarize(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.summarize.server")
    text = "First sentence. Second sentence. Third sentence. Fourth sentence."
    resp = h.call("summarize", text=text, max_sentences=2)
    assert resp["result"]["sentence_count"] == 2
    assert resp["result"]["summary"].startswith("First sentence")
    assert "Third" not in resp["result"]["summary"]


def test_summarize_single_sentence(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.summarize.server")
    resp = h.call("summarize", text="Just one sentence.", max_sentences=3)
    assert resp["result"]["sentence_count"] == 1


def test_extract_json_ok(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.extract_json.server")
    text = 'preamble {"a": 1, "b": "x"} trailing'
    schema = {
        "type": "object",
        "required": ["a", "b"],
        "properties": {"a": {"type": "integer"}, "b": {"type": "string"}},
    }
    resp = h.call_raw("extract_json", {"text": text, "schema": schema})
    assert resp["result"]["data"] == {"a": 1, "b": "x"}


def test_extract_json_missing_field(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.extract_json.server")
    text = '{"a": 1}'
    schema = {"type": "object", "required": ["a", "b"]}
    resp = h.call_raw("extract_json", {"text": text, "schema": schema})
    assert resp["error"]["code"] == -32002


def test_extract_json_wrong_type(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.extract_json.server")
    text = '{"a": "not an int"}'
    schema = {"type": "object", "required": ["a"], "properties": {"a": {"type": "integer"}}}
    resp = h.call_raw("extract_json", {"text": text, "schema": schema})
    assert resp["error"]["code"] == -32002


def test_finish(harness: Callable[[str], ToolHarness]) -> None:
    h = harness("agentlab_tools.finish.server")
    resp = h.call("finish", answer="done")
    assert resp["result"]["answer"] == "done"
    assert resp["result"]["done"] is True
