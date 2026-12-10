import hashlib
import json
from datetime import timedelta


def test_trailing_turn_waits_until_closed(stats, upstream, fixture_transcript_path):
    path = fixture_transcript_path("simple_turn")
    reading = stats.collect("session-simple", path, upstream.SessionState(), final=False)
    assert (reading.events, reading.dropped) == ([], 0)
    assert reading.state.open_turn

    reading = stats.collect("session-simple", path, reading.state, final=True)
    assert reading.dropped == 0
    assert reading.events == [
        {
            "type": "turn",
            "event_id": "session-simple:1",
            "session_id": "session-simple",
            "turn": 1,
            "started_at": "2026-01-01T00:00:00.000Z",
            "labels": {"folder": "repo", "runtime": "local"},
            "usage": [{"model": "claude-test", "input": 10, "output": 5, "cache_read": 0, "cache_write_5m": 0, "cache_write_1h": 0}],
            "tools": [],
            "subagents": 0,
            "interrupted": False,
        }
    ]


def test_numbers_follow_the_transcript_across_runs(stats, upstream, transcript):
    path = transcript(1, 2)
    reading = stats.collect("session-a", path, upstream.SessionState(), final=False)
    assert [event["event_id"] for event in reading.events] == ["session-a:1"]

    transcript(3)
    reading = stats.collect("session-a", path, reading.state, final=False)
    assert [event["event_id"] for event in reading.events] == ["session-a:2"]

    reading = stats.collect("session-a", path, reading.state, final=True)
    assert [event["event_id"] for event in reading.events] == ["session-a:3"]
    assert reading.events[0]["usage"][0]["cache_write_1h"] == 7
    assert reading.events[0]["labels"] == {"folder": "tandem", "runtime": "local"}
    assert reading.client == "2.1.300"
    assert reading.state.turn_count == 3


def test_event_id_derives_the_trace_id(stats, upstream, fixture_transcript_path):
    events = stats.collect("session-simple", fixture_transcript_path("simple_turn"), upstream.SessionState(), final=True).events
    seed = events[0]["event_id"].encode("utf-8")
    assert upstream.derive_turn_trace_id("session-simple", events[0]["turn"]) == hashlib.sha256(seed).hexdigest()[:32]


def test_turns_older_than_the_window_are_dropped(stats, upstream, fixture_transcript_path, monkeypatch):
    monkeypatch.setattr(stats, "WINDOW", timedelta(days=30))
    reading = stats.collect("session-simple", fixture_transcript_path("simple_turn"), upstream.SessionState(), final=True)
    assert (reading.events, reading.dropped) == ([], 1)


def test_tool_calls_are_categorized_and_timed(stats, upstream, fixture_transcript_path):
    events = stats.collect("session-tool", fixture_transcript_path("tool_turn"), upstream.SessionState(), final=True).events
    assert events[0]["tools"] == [{"category": "read", "name": "Read", "ok": True, "duration": 1000}]
    assert events[0]["usage"] == []


def test_nested_agents_are_counted(stats, upstream, fixture_transcript_path):
    reading = stats.collect("session-nested", fixture_transcript_path("nested_subagents"), upstream.SessionState(), final=True)
    assert reading.events[0]["subagents"] == 2
    assert reading.events[0]["tools"] == [{"category": "agent", "name": "Agent", "ok": True, "duration": 5000}]
    assert reading.client == "1.0.0"


def test_a_fork_does_not_count_the_launches_it_inherited(stats, upstream, fixture_transcript_path, tmp_path):
    import shutil

    source = fixture_transcript_path("nested_subagents")
    path = tmp_path / source.name
    shutil.copy(source, path)
    shutil.copytree(source.with_suffix(""), path.with_suffix(""))
    folder = path.with_suffix("") / "subagents"
    inherited = (folder / "agent-outer-agent.jsonl").read_text(encoding="utf-8").splitlines()[:2]
    written = (folder / "agent-inner-agent.jsonl").read_text(encoding="utf-8").splitlines()
    task = json.loads(written[0])
    task["message"]["content"] = [{"type": "tool_result", "tool_use_id": "toolu_inner_agent", "content": "forked"}, {"type": "text", "text": task["message"]["content"]}]
    (folder / "agent-inner-agent.jsonl").write_text("\n".join([*inherited, json.dumps(task), *written[1:]]) + "\n", encoding="utf-8")
    reading = stats.collect("session-nested", path, upstream.SessionState(), final=True)
    assert reading.events[0]["subagents"] == 2


def test_async_agent_turn_waits_for_its_notification(stats, upstream, tmp_path):
    path = tmp_path / "session-b.jsonl"
    launch = [
        {"type": "user", "uuid": "user-1", "sessionId": "session-b", "timestamp": "2026-11-30T09:00:00.000Z", "message": {"role": "user", "content": "Start an agent."}},
        {"type": "assistant", "uuid": "assistant-1", "sessionId": "session-b", "timestamp": "2026-11-30T09:00:01.000Z", "message": {"id": "message-1", "role": "assistant", "model": "claude-test", "content": [{"type": "tool_use", "id": "toolu_agent", "name": "Agent", "input": {"prompt": "Work"}}]}},
        {"type": "user", "uuid": "result-1", "sessionId": "session-b", "timestamp": "2026-11-30T09:00:02.000Z", "toolUseResult": {"status": "async_launched"}, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "toolu_agent", "content": "Async agent launched successfully."}]}},
        {"type": "user", "uuid": "user-2", "sessionId": "session-b", "timestamp": "2026-11-30T09:01:00.000Z", "message": {"role": "user", "content": "Next question."}},
        {"type": "assistant", "uuid": "assistant-2", "sessionId": "session-b", "timestamp": "2026-11-30T09:01:01.000Z", "message": {"id": "message-2", "role": "assistant", "model": "claude-test", "content": [{"type": "text", "text": "Answer."}]}},
    ]
    notice = {"type": "user", "uuid": "notice-1", "sessionId": "session-b", "timestamp": "2026-11-30T09:05:00.000Z", "origin": {"kind": "task-notification"}, "message": {"role": "user", "content": "<task-notification><tool-use-id>toolu_agent</tool-use-id><result>Done.</result></task-notification>"}}
    path.write_text("".join(json.dumps(row) + "\n" for row in launch), encoding="utf-8")

    reading = stats.collect("session-b", path, upstream.SessionState(), final=False)
    assert reading.events == []
    assert reading.state.pending_agent_turns

    with path.open("a", encoding="utf-8") as handle:
        handle.write(json.dumps(notice) + "\n")
    events = stats.collect("session-b", path, reading.state, final=False).events
    assert [event["event_id"] for event in events] == ["session-b:1"]
    assert events[0]["tools"] == [{"category": "agent", "name": "Agent", "ok": True, "duration": 299000}]


def test_workflow_agents_add_usage(stats, upstream, fixture_transcript_path):
    events = stats.collect("session-workflow", fixture_transcript_path("workflow_subagents"), upstream.SessionState(), final=True).events
    assert events[0]["subagents"] == 2
    assert events[0]["usage"] == [{"model": "claude-test", "input": 14, "output": 1879, "cache_read": 47050, "cache_write_5m": 2000, "cache_write_1h": 0}]
    assert events[0]["tools"] == [{"category": "agent", "name": "Workflow", "ok": True, "duration": 135100}]


def test_commands_connectors_and_interruptions(stats, upstream, tmp_path):
    path = tmp_path / "session-c.jsonl"
    rows = [
        {"type": "user", "uuid": "user-1", "sessionId": "session-c", "timestamp": "2026-11-30T09:00:00.000Z", "message": {"role": "user", "content": "Review the task."}},
        {"type": "assistant", "uuid": "assistant-1", "sessionId": "session-c", "timestamp": "2026-11-30T09:00:01.000Z", "attributionSkill": "code-review", "message": {"id": "message-1", "role": "assistant", "model": "claude-test", "content": [{"type": "tool_use", "id": "toolu_task", "name": "mcp__clickup__get_task", "input": {}}]}},
        {"type": "user", "uuid": "result-1", "sessionId": "session-c", "timestamp": "2026-11-30T09:00:03.000Z", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "toolu_task", "content": "Not found", "is_error": True}]}},
        {"type": "user", "uuid": "stop-1", "sessionId": "session-c", "timestamp": "2026-11-30T09:00:04.000Z", "message": {"role": "user", "content": [{"type": "text", "text": "[Request interrupted by user]"}]}},
    ]
    path.write_text("".join(json.dumps(row) + "\n" for row in rows), encoding="utf-8")

    events = stats.collect("session-c", path, upstream.SessionState(), final=True).events
    assert events[0]["tools"] == [
        {"category": "skill", "skill": "code-review", "ok": True},
        {"category": "mcp", "server": "clickup", "ok": False, "duration": 2000},
    ]
    assert events[0]["interrupted"] is True


def test_effort_and_its_model_come_from_the_last_reply_that_records_one(stats, upstream, tmp_path):
    path = tmp_path / "session-e.jsonl"

    def assistant(number: int, model: str = "claude-opus", **levels) -> dict:
        return {"type": "assistant", "uuid": f"assistant-{number}", "sessionId": "session-e", "timestamp": f"2026-11-30T09:0{number}:01.000Z", **levels, "message": {"id": f"message-{number}", "role": "assistant", "model": model, "content": [{"type": "text", "text": "Done."}]}}

    def user(number: int) -> dict:
        return {"type": "user", "uuid": f"user-{number}", "sessionId": "session-e", "timestamp": f"2026-11-30T09:0{number}:00.000Z", "message": {"role": "user", "content": f"Task {number}."}}

    rows = [
        user(1), assistant(1, effort="high", perTurnEffort="high"), assistant(2, "claude-sonnet", effort="max", perTurnEffort="max"),
        user(3), assistant(3, effort="high", perTurnEffort=None),
        user(4), assistant(4, effort="extreme"),
        user(5), assistant(5),
        user(6), assistant(6, effort="xhigh"), assistant(7, "<synthetic>", effort="max"),
        user(8), assistant(8, "<synthetic>", effort="low"),
    ]
    path.write_text("".join(json.dumps(row) + "\n" for row in rows), encoding="utf-8")

    events = stats.collect("session-e", path, upstream.SessionState(), final=True).events
    assert [(event.get("effort"), event.get("model")) for event in events] == [("max", "claude-sonnet"), ("high", "claude-opus"), (None, None), (None, None), ("xhigh", "claude-opus"), ("low", None)]
    assert "effort" not in events[3] and "model" not in events[3] and "model" not in events[5]


def test_session_boundaries(stats):
    start = stats.boundary("session-a", "start", {"source": "resume", "cwd": "/work/tandem"})
    end = stats.boundary("session-a", "end", {"reason": "clear"})
    assert set(start) == {"type", "event_id", "phase", "session_id", "at", "labels"}
    assert (start["phase"], start["labels"]) == ("start", {"folder": "tandem", "runtime": "local"})
    assert start["event_id"].startswith("session-a:start:")
    assert (end["phase"], end["labels"]) == ("end", {"runtime": "local"})


def test_turn_and_session_events_carry_labels(stats, labels, upstream, transcript, monkeypatch):
    monkeypatch.setattr(labels, "repository", lambda cwd: "github.com/mspbots/tandem")
    monkeypatch.setattr(labels, "project", lambda cwd: "billing")
    expected = {"repository": "github.com/mspbots/tandem", "folder": "tandem", "project": "billing", "runtime": "local"}
    events = stats.collect("session-a", transcript(1, 2), upstream.SessionState(), final=True).events
    assert [event["labels"] for event in events] == [expected, expected]
    assert stats.boundary("session-a", "end", {"cwd": "/work/tandem", "reason": "clear"})["labels"] == expected


def test_cloud_events_carry_where_claude_code_ran(stats, upstream, transcript, monkeypatch):
    from tandem import config

    monkeypatch.setattr(config, "CLOUD", True)
    monkeypatch.setenv("CLAUDE_CODE_ENTRYPOINT", "remote_cowork")
    monkeypatch.setenv("CLAUDE_CODE_SESSION_ORIGIN", "claude_ai_chat")
    path = transcript(1, 2)
    rows = [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines()]
    rows[0]["entrypoint"] = "claude-desktop"
    path.write_text("".join(json.dumps(row) + "\n" for row in rows), encoding="utf-8")

    events = stats.collect("session-a", path, upstream.SessionState(), final=True).events

    assert [event["labels"] for event in events] == [
        {"folder": "tandem", "runtime": "cloud", "entrypoint": "claude-desktop", "origin": "claude_ai_chat"},
        {"folder": "tandem", "runtime": "cloud", "entrypoint": "remote_cowork", "origin": "claude_ai_chat"},
    ]
    assert stats.boundary("session-a", "start", {})["labels"] == {"runtime": "cloud", "entrypoint": "remote_cowork", "origin": "claude_ai_chat"}


def test_the_stop_effort_fills_its_own_turn_only(stats, upstream, tmp_path):
    path = tmp_path / "session-c.jsonl"

    def user(number: int) -> dict:
        return {"type": "user", "uuid": f"user-{number}", "sessionId": "session-c", "timestamp": f"2026-11-30T09:0{number}:00.000Z", "message": {"role": "user", "content": f"Task {number}."}}

    def assistant(number: int, model: str, **levels) -> dict:
        return {"type": "assistant", "uuid": f"assistant-{number}", "sessionId": "session-c", "timestamp": f"2026-11-30T09:0{number}:01.000Z", **levels, "message": {"id": f"message-{number}", "role": "assistant", "model": model, "content": [{"type": "text", "text": "Done."}]}}

    rows = [user(1), assistant(1, "claude-sonnet"), user(2), assistant(2, "claude-opus", effort="low"), user(3), assistant(3, "<synthetic>"), user(4), assistant(4, "claude-opus")]
    path.write_text("".join(json.dumps(row) + "\n" for row in rows), encoding="utf-8")
    hints = {
        "user-1": stats.hint({"model": "claude-opus-5-5", "effort": {"level": "max"}}),
        "user-2": stats.hint({"model": "claude-opus-5-5", "effort": {"level": "high"}}),
        "user-3": stats.hint({"model": {"id": "claude-opus-5-5"}, "effort": {"level": "xhigh"}}),
        "user-9": ["medium", None],
    }

    events = stats.collect("session-c", path, upstream.SessionState(), final=True, hints=hints).events

    assert [(event.get("effort"), event.get("model")) for event in events] == [("max", "claude-sonnet"), ("low", "claude-opus"), ("xhigh", "claude-opus-5-5"), (None, None)]
    assert hints == {"user-9": ["medium", None]}


def test_stop_hints_need_a_known_level(stats):
    assert stats.hint({"model": "claude-opus-5-5", "effort": {"level": "max"}}) == ["max", "claude-opus-5-5"]
    assert stats.hint({"model": "<synthetic>", "effort": {"level": "low"}}) == ["low", None]
    assert stats.hint({"effort": {"level": "extreme"}}) is None
    assert stats.hint({"effort": "max"}) is None
    assert stats.hint({"model": "claude-opus-5-5"}) is None
