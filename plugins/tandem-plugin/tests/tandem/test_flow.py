import json
import os
import time
from dataclasses import replace
from datetime import timedelta
from types import SimpleNamespace

import pytest
from tandem import config, progress, sender, transcripts
from tandem.config import Settings

SETTINGS = Settings(token="token-1", upload=False, debug=False, limit=20000, images=True)


@pytest.fixture
def gateway(data, monkeypatch):
    state = SimpleNamespace(events=[], sent=[], paths=[], clients=[], status=200)

    def request(method, path, token="", body=None, timeout=5, client=""):
        state.paths.append(path)
        if path == "/v1/events" and state.status == 200:
            state.events.extend(event["event_id"] for event in body["events"])
            state.sent.extend(body["events"])
            state.clients.append(client)
        return state.status, {}, ""

    monkeypatch.setattr(sender, "request", request)
    return state


@pytest.fixture
def uploads(upstream, monkeypatch):
    from tandem import content

    calls = []
    monkeypatch.setattr(content, "launch", lambda session, transcript, log, final: calls.append((session, final)) or True)
    return calls


@pytest.fixture
def flow(stats, gateway, uploads, tmp_path, monkeypatch):
    from tandem import flow

    monkeypatch.setattr(transcripts, "PROJECTS", tmp_path / "home")
    return flow


def test_stop_sends_closed_turns(flow, gateway, uploads, transcript, log):
    path = transcript(1, 2)
    assert flow.track("session-a", path, SETTINGS, log) == 1
    assert gateway.events == ["session-a:1"]
    assert gateway.clients == ["2.1.300"]
    record = progress.read("session-a")
    assert (record["queue"], record["ended"], record["client"]) == ([], False, "2.1.300")
    assert uploads == []


def test_failed_delivery_is_retried(flow, gateway, uploads, transcript, log):
    settings = replace(SETTINGS, upload=True)
    gateway.status = 503
    path = transcript(1, 2)
    assert flow.track("session-a", path, settings, log) == 0
    assert [event["event_id"] for event in progress.read("session-a")["queue"]] == ["session-a:1"]
    assert uploads == []

    gateway.status = 200
    transcript(3)
    assert flow.track("session-a", path, settings, log) == 2
    assert gateway.events == ["session-a:1", "session-a:2"]
    assert uploads == [("session-a", False)]


def test_halted_token_keeps_the_queue(flow, gateway, uploads, transcript, log):
    sender.HALT.parent.mkdir(parents=True, exist_ok=True)
    sender.HALT.write_text(sender.fingerprint("token-1"), encoding="utf-8")
    path = transcript(1, 2)
    assert flow.track("session-a", path, replace(SETTINGS, upload=True), log) == 0
    assert gateway.paths == []
    assert uploads == []
    assert len(progress.read("session-a")["queue"]) == 1


def test_locked_session_is_skipped(flow, gateway, transcript, log):
    path = transcript(1, 2)
    with progress.locked("session-a", 0):
        assert flow.track("session-a", path, SETTINGS, log, wait=0) == 0
    assert gateway.paths == []


def test_session_end_flushes_everything(flow, gateway, uploads, transcript, log):
    path = transcript(1)
    flow.report({"session_id": "session-a", "transcript_path": str(path), "reason": "clear"}, replace(SETTINGS, upload=True), log, final=True)
    assert gateway.events[0] == "session-a:1"
    assert gateway.events[1].startswith("session-a:end:")
    assert uploads == [("session-a", True)]
    assert progress.read("session-a")["ended"] is True


def test_session_start_finishes_idle_sessions(flow, gateway, uploads, transcript, log, monkeypatch):
    config.store("token-1")
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "true")
    path = transcript(1)
    settings = replace(SETTINGS, upload=True)
    flow.track("session-a", path, settings, log)
    assert gateway.events == []
    past = time.time() - 2 * flow.IDLE
    os.utime(path, (past, past))

    payload = {"session_id": "session-b", "transcript_path": str(path.with_name("session-b.jsonl")), "source": "startup"}
    flow.start(payload, settings, log)
    assert gateway.paths[0] == "/v1/config"
    assert gateway.events[0].startswith("session-b:start:")
    assert gateway.events[1:] == ["session-a:1"]
    assert uploads == [("session-a", False), ("session-a", True)]
    assert progress.read("session-a")["ended"] is True

    flow.start(payload, settings, log)
    assert uploads == [("session-a", False), ("session-a", True)]


def test_session_start_finishes_cut_off_session_ends(flow, gateway, uploads, transcript, log, monkeypatch):
    from tandem import content

    config.store("token-1")
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "true")
    path = transcript(1)
    settings = replace(SETTINGS, upload=True)
    monkeypatch.setattr(content, "launch", lambda session, transcript, log, final: False)
    flow.report({"session_id": "session-a", "transcript_path": str(path)}, settings, log, final=True)
    record = progress.read("session-a")
    assert (record["closed"], record["ended"], uploads) == (True, False, [])
    assert gateway.events[0] == "session-a:1"

    monkeypatch.setattr(content, "launch", lambda session, transcript, log, final: uploads.append((session, final)) or True)
    flow.start({"session_id": "session-b"}, settings, log)
    assert uploads == [("session-a", True)]
    assert progress.read("session-a")["ended"] is True


def test_session_start_resumes_the_uploads_left_in_the_queue(flow, gateway, log, monkeypatch):
    from tandem import content

    config.store("token-1")
    calls = []
    monkeypatch.setattr(content, "resume", lambda logger: calls.append(logger))
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "false")
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    assert calls == []
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "true")
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    assert calls == [log]


def test_session_start_signs_in_again_when_the_token_is_refused(flow, gateway, log, monkeypatch):
    from tandem import background

    calls = []
    monkeypatch.setattr(background, "login", lambda logger: calls.append(logger) or True)
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    assert calls == []
    gateway.status = 401
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    assert calls == [log]


def test_session_start_skips_active_sessions(flow, gateway, uploads, transcript, log):
    path = transcript(1)
    flow.track("session-a", path, SETTINGS, log)
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    assert "session-a:1" not in gateway.events


def test_backfill_registers_recent_sessions_once_per_token(flow, transcript, log, tmp_path, monkeypatch):
    from tandem import stats

    monkeypatch.setattr(transcripts, "PROJECTS", tmp_path)
    monkeypatch.setattr(stats, "WINDOW", timedelta(days=30))
    recent = transcript(1)
    old = recent.with_name("session-old.jsonl")
    old.write_bytes(recent.read_bytes())
    past = time.time() - 40 * 86400
    os.utime(old, (past, past))
    known = recent.with_name("session-known.jsonl")
    known.write_bytes(recent.read_bytes())
    progress.write("session-known", {**progress.read("session-known"), "client": "2.1.299"})

    flow.backfill("token-1", log)
    assert progress.read("session-a") == {"stats": {}, "queue": [], "client": "", "transcript_path": str(recent)}
    assert not progress.path("session-old").exists()
    assert "transcript_path" not in progress.read("session-known")

    progress.path("session-a").unlink()
    flow.backfill("token-1", log)
    assert not progress.path("session-a").exists()
    flow.backfill("token-2", log)
    assert progress.path("session-a").exists()


def test_session_start_sends_the_backfill(flow, gateway, uploads, transcript, log, tmp_path, monkeypatch):
    monkeypatch.setattr(transcripts, "PROJECTS", tmp_path)
    path = transcript(1, 2)
    past = time.time() - 2 * flow.IDLE
    os.utime(path, (past, past))
    settings = replace(SETTINGS, upload=True)

    flow.start({"session_id": "session-b"}, settings, log)
    assert gateway.events[0].startswith("session-b:start:")
    assert gateway.events[1:] == ["session-a:1", "session-a:2"]
    assert uploads == [("session-a", True)]
    assert progress.read("session-a")["ended"] is True

    flow.start({"session_id": "session-c"}, settings, log)
    assert gateway.events[-1].startswith("session-c:start:")
    assert uploads == [("session-a", True)]


def test_backfill_waits_for_sessions_still_in_use(flow, gateway, uploads, transcript, log, tmp_path, monkeypatch):
    monkeypatch.setattr(transcripts, "PROJECTS", tmp_path)
    transcript(1, 2)
    flow.start({"session_id": "session-b"}, replace(SETTINGS, upload=True), log)
    assert progress.path("session-a").exists()
    assert "session-a:1" not in gateway.events
    assert uploads == []


def test_drain_uploads_with_the_token_of_the_hook(flow, log, monkeypatch):
    from tandem import content

    calls = []
    monkeypatch.setattr(content, "drain", lambda token, logger: calls.append(token))
    flow.handle("drain", {}, SETTINGS, log)
    assert calls == ["token-1"]


def test_finish_reports_the_session_end(flow, gateway, uploads, transcript, log):
    path = transcript(1)
    flow.handle("finish", {"session_id": "session-a", "transcript_path": str(path)}, SETTINGS, log)
    assert gateway.events[0] == "session-a:1"
    assert progress.read("session-a")["closed"] is True


def test_excluded_sessions_stay_on_the_machine(flow, gateway, uploads, transcript, log):
    path = transcript(1, 2)
    settings = replace(SETTINGS, upload=True, exclusions=({"folder": "TANDEM"},))
    assert flow.track("session-a", path, settings, log, extra=[{"event_id": "session-a:start:1", "labels": {"folder": "tandem"}}], final=True) == 0
    assert gateway.events == []
    assert uploads == []
    assert progress.read("session-a")["excluded"] is True
    transcript(3)
    flow.track("session-a", path, replace(settings, exclusions=()), log, final=True)
    assert gateway.events == ["session-a:3"]
    assert uploads == []


def test_other_sessions_are_not_excluded(flow, gateway, uploads, transcript, log):
    path = transcript(1, 2)
    flow.track("session-a", path, replace(SETTINGS, upload=True, exclusions=({"folder": "private-*"},)), log, final=True)
    assert gateway.events == ["session-a:1", "session-a:2"]
    assert uploads == [("session-a", True)]


def test_cloud_sessions_neither_sign_in_nor_send_other_sessions(flow, gateway, uploads, transcript, log, monkeypatch):
    from tandem import background

    calls = []
    monkeypatch.setattr(background, "login", lambda logger: calls.append(logger) or True)
    monkeypatch.setattr(flow, "backfill", lambda token, logger: calls.append("backfill"))
    path = transcript(1, 2)
    flow.track("session-a", path, SETTINGS, log)
    transcript(3)
    monkeypatch.setattr(config, "CLOUD", True)
    gateway.status = 401
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    gateway.status = 200
    flow.start({"session_id": "session-b"}, SETTINGS, log)
    assert calls == []
    assert [event for event in gateway.events if event.startswith("session-a")] == ["session-a:1"]


def test_stop_keeps_the_effort_for_the_turn_it_ended(flow, gateway, uploads, tmp_path, log):
    path = tmp_path / "session-c.jsonl"

    def rows(number: int) -> list[dict]:
        return [
            {"type": "user", "uuid": f"user-{number}", "sessionId": "session-c", "timestamp": f"2026-11-30T09:0{number}:00.000Z", "message": {"role": "user", "content": f"Task {number}."}},
            {"type": "assistant", "uuid": f"assistant-{number}", "sessionId": "session-c", "timestamp": f"2026-11-30T09:0{number}:01.000Z", "message": {"id": f"message-{number}", "role": "assistant", "model": "claude-opus-5-5", "content": [{"type": "text", "text": "Done."}], "usage": {"input_tokens": 1, "output_tokens": 1}}},
        ]

    def stop(number: int) -> None:
        with path.open("a", encoding="utf-8") as handle:
            handle.writelines(json.dumps(row) + "\n" for row in rows(number))
        flow.report({"session_id": "session-c", "transcript_path": str(path), "model": "claude-opus-5-5", "effort": {"level": ["max", "low"][number - 1]}}, SETTINGS, log, final=False)

    stop(1)
    assert progress.read("session-c")["hints"] == {"user-1": ["max", "claude-opus-5-5"]}
    stop(2)
    assert progress.read("session-c")["hints"] == {"user-2": ["low", "claude-opus-5-5"]}
    flow.report({"session_id": "session-c", "transcript_path": str(path)}, SETTINGS, log, final=True)
    assert [(event["turn"], event["effort"], event["model"]) for event in gateway.sent if event["type"] == "turn"] == [(1, "max", "claude-opus-5-5"), (2, "low", "claude-opus-5-5")]
    assert progress.read("session-c")["hints"] == {}


def test_in_the_cloud_each_stop_sends_the_turn_it_ended(flow, gateway, uploads, tmp_path, log, monkeypatch):
    path = tmp_path / "session-d.jsonl"
    monkeypatch.setattr(config, "CLOUD", True)

    def stop(number: int, level: str) -> None:
        rows = [
            {"type": "user", "uuid": f"user-{number}", "sessionId": "session-d", "timestamp": f"2026-11-30T09:0{number}:00.000Z", "message": {"role": "user", "content": f"Task {number}."}},
            {"type": "assistant", "uuid": f"assistant-{number}", "sessionId": "session-d", "timestamp": f"2026-11-30T09:0{number}:01.000Z", "message": {"id": f"message-{number}", "role": "assistant", "model": "claude-opus-5-5", "content": [{"type": "text", "text": "Done."}], "usage": {"input_tokens": 1, "output_tokens": 1}}},
        ]
        with path.open("a", encoding="utf-8") as handle:
            handle.writelines(json.dumps(row) + "\n" for row in rows)
        flow.report({"session_id": "session-d", "transcript_path": str(path), "model": "claude-opus-5-5", "effort": {"level": level}}, SETTINGS, log, final=False)

    stop(1, "max")
    assert [(event["turn"], event["effort"]) for event in gateway.sent if event["type"] == "turn"] == [(1, "max")]
    stop(2, "low")
    assert [(event["turn"], event["effort"]) for event in gateway.sent if event["type"] == "turn"] == [(1, "max"), (2, "low")]
    assert not [event for event in gateway.sent if event["type"] == "session"]
    assert progress.read("session-d")["hints"] == {}
