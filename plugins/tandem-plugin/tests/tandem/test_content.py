import json
import subprocess
import sys

import pytest


def test_send_runs_the_trace_wrapper(upstream, log, monkeypatch, tmp_path):
    from tandem import background, content

    calls = []

    def run(command, **options):
        calls.append((command, options))
        return subprocess.CompletedProcess(command, 0)

    monkeypatch.setattr(content.subprocess, "run", run)
    path = tmp_path / "session-a.jsonl"
    assert content.send("session-a", path, log, final=True) is True
    command, options = calls[0]
    assert command == [sys.executable, str(background.HOOK), "trace"]
    assert json.loads(options["input"]) == {"session_id": "session-a", "transcript_path": str(path), "hook_event_name": "SessionEnd"}
    assert options["env"]["CC_LANGFUSE_TRACE_SEED"] == "session-a"
    assert options["env"]["LANGFUSE_OTEL_COMPRESSION"] == "gzip"
    assert options["env"]["LANGFUSE_MEDIA_UPLOAD_THREAD_COUNT"] == "8"
    assert options["timeout"] == content.TIMEOUT


def test_send_tells_a_timeout_from_a_failure(upstream, log, monkeypatch, tmp_path):
    from tandem import content

    def hung(command, **options):
        raise subprocess.TimeoutExpired(command, options["timeout"])

    def missing(command, **options):
        raise OSError("no python")

    monkeypatch.setattr(content.subprocess, "run", hung)
    assert content.send("session-a", tmp_path / "session-a.jsonl", log, final=False) is None
    monkeypatch.setattr(content.subprocess, "run", missing)
    assert content.send("session-a", tmp_path / "session-a.jsonl", log, final=False) is False


def test_sync_launches_uploads_and_skips_under_the_lock(upstream, data, log, monkeypatch, tmp_path):
    from tandem import content, progress

    calls = []
    monkeypatch.setattr(content, "launch", lambda session, path, log, final: calls.append(("launch", final)) or True)
    monkeypatch.setattr(content, "skip", lambda session, path, state: calls.append(("skip", state.offset)))
    monkeypatch.setattr(content, "WAIT", 0)
    path = tmp_path / "session-a.jsonl"
    state = upstream.SessionState(offset=7)
    with progress.locked("langfuse", 0):
        assert content.sync("session-a", path, state, log, upload=False, final=False) is False
        assert content.sync("session-a", path, state, log, upload=True, final=True) is True
    assert content.sync("session-a", path, state, log, upload=False, final=False) is True
    assert calls == [("launch", True), ("skip", 7)]


@pytest.fixture
def workers(data, monkeypatch):
    from tandem import background

    calls = []
    monkeypatch.setattr(background, "detach", lambda command, payload, log: calls.append((command, payload)) or True)
    return calls


def test_launch_enqueues_and_starts_one_worker(workers, log, tmp_path):
    from tandem import content, progress

    path = tmp_path / "session-a.jsonl"
    assert content.launch("session-a", path, log, final=True) is True
    assert dict(content.queue()["session-a"], stamp=0) == {"transcript_path": str(path), "final": True, "stamp": 0}
    assert workers == [("drain", {})]

    with progress.locked("langfuse", 0):
        assert content.launch("session-b", path, log, final=False) is True
    assert "session-b" in content.queue()
    assert workers == [("drain", {})]


def test_resume_starts_a_worker_only_for_a_queue(workers, log, tmp_path):
    from tandem import content

    content.resume(log)
    assert workers == []
    content.queue()["session-a"] = {"transcript_path": str(tmp_path / "a.jsonl"), "final": True, "stamp": 1}
    content.resume(log)
    assert workers == [("drain", {})]


def test_sync_without_upload_drops_the_queued_entry(upstream, workers, log, monkeypatch, tmp_path):
    from tandem import content

    monkeypatch.setattr(content, "skip", lambda session, path, state: None)
    path = tmp_path / "session-a.jsonl"
    assert content.sync("session-a", path, upstream.SessionState(), log, upload=False, final=False) is True
    assert not content.UPLOADS.exists()
    content.launch("session-a", path, log, final=False)
    assert content.sync("session-a", path, upstream.SessionState(), log, upload=False, final=False) is True
    assert "session-a" not in content.queue()


def test_drain_sends_oldest_first_and_pauses_only_between_sends(workers, log, monkeypatch, tmp_path):
    from tandem import content

    sent, pauses = [], []
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append((session, final)) or True)
    monkeypatch.setattr(content.time, "sleep", pauses.append)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=False)
    content.launch("session-b", tmp_path / "b.jsonl", log, final=True)
    content.drain("token-1", log)
    assert sent == [("session-a", False), ("session-b", True)]
    assert pauses == [content.PACE]
    assert len(content.queue()) == 0


def test_drain_moves_a_session_updated_while_it_was_sending_to_the_back(workers, log, monkeypatch, tmp_path):
    from tandem import content

    sent = []

    def send(session, path, log, final):
        sent.append(session)
        if len(sent) == 1:
            content.queue()[session] = {**content.queue()[session], "stamp": 999}
        return True

    monkeypatch.setattr(content, "send", send)
    monkeypatch.setattr(content, "PACE", 0)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=False)
    content.launch("session-b", tmp_path / "b.jsonl", log, final=False)
    content.drain("token-1", log)
    assert sent == ["session-a", "session-b", "session-a"]
    assert len(content.queue()) == 0


def test_drain_stops_on_a_failure_and_retries_the_entry_last(workers, log, monkeypatch, tmp_path):
    from tandem import content

    monkeypatch.setattr(content, "send", lambda session, path, log, final: False)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=False)
    content.launch("session-b", tmp_path / "b.jsonl", log, final=False)
    content.drain("token-1", log)
    assert list(content.queue()) == ["session-b", "session-a"]


def test_drain_sends_the_others_before_a_session_that_timed_out(workers, log, monkeypatch, tmp_path):
    from tandem import content

    left = {"session-a": [5], "session-b": [5, 2, 2], "session-c": [0]}
    sent = []

    def send(session, path, log, final):
        sent.append((session, final))
        return None if session == "session-a" else True

    monkeypatch.setattr(content, "CHUNK", 3)
    monkeypatch.setattr(content, "PACE", 0)
    monkeypatch.setattr(content, "unread", lambda session, transcript: left[session].pop(0))
    monkeypatch.setattr(content, "send", send)
    for session in left:
        content.launch(session, tmp_path / f"{session}.jsonl", log, final=True)
    content.drain("token-1", log)
    assert sent == [("session-a", False), ("session-b", False), ("session-c", True), ("session-b", True)]
    assert list(content.queue()) == ["session-a"]


def test_drain_stops_after_two_timeouts_in_a_row(workers, log, monkeypatch, tmp_path):
    from tandem import content

    sent = []
    monkeypatch.setattr(content, "PACE", 0)
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append(session))
    for session in ("session-a", "session-b", "session-c"):
        content.launch(session, tmp_path / f"{session}.jsonl", log, final=False)
    content.drain("token-1", log)
    assert sent == ["session-a", "session-b"]
    assert list(content.queue()) == ["session-c", "session-a", "session-b"]


def test_drain_waits_while_paused(workers, log, monkeypatch, tmp_path):
    from tandem import content, sender

    sent = []
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append(session) or True)
    sender.fail(60)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=False)
    content.drain("token-1", log)
    assert sent == []
    assert "session-a" in content.queue()


def test_drain_waits_while_the_token_is_halted(workers, log, monkeypatch, tmp_path):
    from tandem import content, sender

    sent = []
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append(session) or True)
    sender.HALT.parent.mkdir(parents=True, exist_ok=True)
    sender.HALT.write_text(sender.fingerprint("token-1"), encoding="utf-8")
    content.launch("session-a", tmp_path / "a.jsonl", log, final=False)
    content.drain("token-1", log)
    assert sent == []
    assert "session-a" in content.queue()


def test_drain_is_a_single_worker(workers, log, monkeypatch, tmp_path):
    from tandem import content, progress

    sent = []
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append(session) or True)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=False)
    with progress.locked("langfuse", 0):
        content.drain("token-1", log)
    assert sent == []


def test_drain_sends_a_long_session_in_chunks_and_finishes_it_last(workers, log, monkeypatch, tmp_path):
    from tandem import content

    left = {"session-a": [5, 2, 2], "session-b": [0]}
    sent = []
    monkeypatch.setattr(content, "CHUNK", 3)
    monkeypatch.setattr(content, "PACE", 0)
    monkeypatch.setattr(content, "unread", lambda session, transcript: left[session].pop(0))
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append((session, final)) or True)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=True)
    content.launch("session-b", tmp_path / "b.jsonl", log, final=True)
    content.drain("token-1", log)
    assert sent == [("session-a", False), ("session-b", True), ("session-a", True)]
    assert len(content.queue()) == 0


def test_drain_stops_on_a_chunk_that_made_no_progress(workers, log, monkeypatch, tmp_path):
    from tandem import content

    sent = []
    monkeypatch.setattr(content, "CHUNK", 3)
    monkeypatch.setattr(content, "unread", lambda session, transcript: 5)
    monkeypatch.setattr(content, "send", lambda session, path, log, final: sent.append(session) or True)
    content.launch("session-a", tmp_path / "a.jsonl", log, final=True)
    content.drain("token-1", log)
    assert sent == ["session-a"]
    assert "session-a" in content.queue()


def test_unread_counts_the_bytes_after_the_content_offset(upstream, transcript):
    from tandem import content

    path = transcript(1, 2)
    size = path.stat().st_size
    assert content.unread("session-a", path) == size
    upstream.save_session_state(upstream.load_hook_state(), content.key("session-a", path), upstream.SessionState(offset=10))
    assert content.unread("session-a", path) == size - 10
    assert content.unread("session-a", path.with_name("missing.jsonl")) == 0


def test_key_is_the_state_key_the_hook_uses(upstream, transcript):
    from tandem import content

    path = transcript(1)
    detour = path.parent / ".." / path.parent.name / path.name
    _, resolved = upstream.get_session_id_and_transcript_path({"session_id": "session-a", "transcript_path": str(detour)})
    assert content.key("session-a", detour) == content.key("session-a", path) == upstream.get_session_state_key("session-a", str(resolved))


def test_bounded_reading_stops_before_the_next_prompt(upstream, transcript, monkeypatch):
    from tandem import content

    monkeypatch.setattr(content, "CHUNK", 10)
    path = transcript(1, 2, 3)
    read = content.bounded(upstream.read_new_jsonl)
    state = upstream.SessionState()
    chunks = []
    while state.offset < path.stat().st_size:
        rows, state = read(path, state)
        chunks.append([row["uuid"] for row in rows])
    assert chunks == [["user-1", "assistant-1"], ["user-2", "assistant-2"], ["user-3", "assistant-3"]]
    assert state.buffer == ""


def test_bounded_reading_keeps_the_rest_of_a_turn_together(upstream, tmp_path, monkeypatch):
    from tandem import content

    def row(uuid, content, **extra):
        return {"type": "user", "uuid": uuid, "sessionId": "session-a", "message": {"role": "user", "content": content}, **extra}

    rows = [
        row("user-1", "question 1"),
        {"type": "assistant", "uuid": "assistant-1", "sessionId": "session-a", "message": {"id": "message-1", "role": "assistant", "content": [{"type": "tool_use", "id": "tool-1", "name": "Read", "input": {}}]}},
        row("result-1", [{"type": "tool_result", "tool_use_id": "tool-1", "content": "output"}]),
        row("meta-1", "caveat", isMeta=True),
        row("notice-1", "<task-notification>done</task-notification>"),
        row("stop-1", "[Request interrupted by user]"),
        {**row("copied-1", "question from the original"), "sessionId": "session-original"},
        row("user-2", "question 2"),
    ]
    path = tmp_path / "session-a.jsonl"
    path.write_text("".join(json.dumps(item) + "\n" for item in rows), encoding="utf-8")
    monkeypatch.setattr(content, "CHUNK", 10)
    read = content.bounded(upstream.read_new_jsonl)
    first, state = read(path, upstream.SessionState())
    assert [item["uuid"] for item in first] == [item["uuid"] for item in rows[:-1]]
    second, state = read(path, state)
    assert [item["uuid"] for item in second] == ["user-2"]
    assert state.offset == path.stat().st_size


def test_chunks_number_turns_like_one_pass(upstream, transcript, monkeypatch):
    from tandem import content

    transcript(1, 2, 3, session="session-original")
    path = transcript(4, 5, 6)
    _, whole = upstream.get_new_turns_from_transcript(path, upstream.SessionState(), session_id="session-a")
    monkeypatch.setattr(content, "CHUNK", 10)
    monkeypatch.setattr(upstream, "read_new_jsonl", content.bounded(upstream.read_new_jsonl))
    state = upstream.SessionState()
    while state.offset < path.stat().st_size:
        _, state = upstream.get_new_turns_from_transcript(path, state, session_id="session-a")
    assert state.turn_numbers == whole.turn_numbers == {"user-4": 4, "user-5": 5, "user-6": 6}


def test_ship_halves_an_oversized_batch_and_drops_a_single_oversized_span(upstream, monkeypatch):
    from tandem import content

    monkeypatch.setattr(content, "LIMIT", 10)
    sent = []

    def send(spans):
        if sum(spans) > 10:
            return False
        sent.append(spans)
        return True

    assert content.ship([4, 4, 4, 12], send, sum) is True
    assert sent == [[4, 4], [4]]
    assert content.ship([3], lambda spans: False, sum) is False


def test_trace_reads_only_what_a_fork_wrote(upstream, monkeypatch, tmp_path):
    from tandem import content

    rows = [
        {"type": "user", "uuid": "parent-prompt", "message": {"role": "user", "content": "audit everything"}},
        {"type": "assistant", "uuid": "launch", "message": {"role": "assistant", "content": [{"type": "tool_use", "id": "toolu_fork", "name": "Agent", "input": {}}]}},
        {"type": "user", "uuid": "task", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "toolu_fork", "content": "forked"}, {"type": "text", "text": "audit the units page"}]}},
        {"type": "assistant", "uuid": "work", "message": {"role": "assistant", "content": [{"type": "text", "text": "Done."}]}},
    ]
    path = tmp_path / "agent-fork.jsonl"
    path.write_text("".join(json.dumps(row) + "\n" for row in rows), encoding="utf-8")
    (tmp_path / "agent-fork.meta.json").write_text(json.dumps({"agentType": "fork", "isFork": True, "toolUseId": "toolu_fork"}), encoding="utf-8")
    monkeypatch.setattr(content, "watch", lambda: [True])
    seen = {}

    def main():
        seen["rows"] = upstream.read_subagent_jsonl(path)
        return 0

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 0
    assert [row["uuid"] for row in seen["rows"]] == ["task", "work"]
    assert seen["rows"][0]["message"]["content"] == [{"type": "text", "text": "audit the units page"}]


def test_seeded_spans_keep_their_ids_when_sent_again(upstream):
    from datetime import UTC, datetime

    from tandem import content

    class Random:
        def generate_span_id(self):
            return 7

        def generate_trace_id(self):
            return 9

        def is_trace_id_random(self):
            return True

    class Client:
        def __init__(self):
            self._otel_tracer = type("Tracer", (), {"id_generator": Random()})()

    class Parent:
        def get_span_context(self):
            return type("Context", (), {"trace_id": int("ab" * 16, 16)})()

    def start(langfuse, **keywords):
        return langfuse._otel_tracer.id_generator.generate_span_id()

    when = datetime(2026, 12, 5, tzinfo=UTC)

    def send():
        emit = content.seeded(start)
        client = Client()
        return [
            emit(client, name="Conversational Turn", as_type="span", start_time=when, forced_trace_id="ab" * 16, as_root=True),
            emit(client, name="claude", as_type="generation", start_time=when, parent_otel_span=Parent(), metadata={"assistant_index": 0}),
            emit(client, name="Tool: Read", as_type="tool", start_time=when, parent_otel_span=Parent(), metadata={"tool_id": "tool-1"}),
            emit(client, name="Tool: Read", as_type="tool", start_time=when, parent_otel_span=Parent(), metadata={"tool_id": "tool-2"}),
            emit(client, name="Tool: Read", as_type="tool", start_time=when, parent_otel_span=Parent(), metadata={"tool_id": "tool-2"}),
        ]

    first = send()
    assert first == send()
    assert len(set(first)) == len(first)
    stable = content.Stable(Random())
    assert (stable.generate_span_id(), stable.generate_trace_id(), stable.is_trace_id_random()) == (7, 9, True)


def test_trace_runs_upstream_with_an_uncapped_flush(upstream, monkeypatch):
    from tandem import content

    monkeypatch.setattr(content, "watch", lambda: [True])
    original = upstream._start_backdated
    seen = {}

    def main():
        seen["flush"] = upstream.flush_and_shutdown_langfuse_client
        seen["start"] = upstream._start_backdated
        return 7

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 7
    assert seen["flush"] is content.flush
    assert seen["start"] is not original


def test_trace_redacts_what_the_client_sends(upstream, monkeypatch):
    from tandem import content, redaction

    received = {}
    monkeypatch.setattr(upstream.Langfuse, "__init__", lambda client, **keywords: received.update(keywords), raising=False)
    monkeypatch.setattr(content, "watch", lambda: [True])

    def main():
        upstream.Langfuse(public_key="pk-lf-test")
        return 0

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 0
    assert received == {"public_key": "pk-lf-test", "mask": redaction.redact}


def test_trace_sends_each_message_once(upstream, monkeypatch, tmp_path):
    from tandem import content

    emitted = []
    monkeypatch.setattr(upstream, "emit_turn_observations", lambda *arguments, **keywords: emitted.append((arguments, keywords)))
    monkeypatch.setattr(content, "watch", lambda: [True])
    seen = {}

    def main():
        seen["history"] = upstream.build_session_history(tmp_path / "session-a.jsonl", {})
        upstream.emit_turn_observations("client", "span", "turn", generation_name="Agent", history_prefix=[{"role": "user", "content": "earlier"}])
        return 0

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 0
    assert seen["history"] is None
    assert emitted == [(("client", "span", "turn"), {"generation_name": "Agent", "history_prefix": None})]


def test_trace_reads_the_transcript_in_chunks(upstream, transcript, monkeypatch):
    from tandem import content

    monkeypatch.setattr(content, "watch", lambda: [True])
    monkeypatch.setattr(content, "CHUNK", 10)
    path = transcript(1, 2)
    seen = {}

    def main():
        rows, _ = upstream.read_new_jsonl(path, upstream.SessionState())
        seen["rows"] = [row["uuid"] for row in rows]
        return 0

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 0
    assert seen["rows"] == ["user-1", "assistant-1"]


def test_a_failed_export_keeps_the_saved_progress(data, upstream, monkeypatch):
    from tandem import content, sender

    exports = [True]
    upstream.save_session_state({}, "session-a", upstream.SessionState(offset=10))
    monkeypatch.setattr(content, "watch", lambda: exports)

    def main():
        upstream.save_session_state(upstream.load_hook_state(), "session-a", upstream.SessionState(offset=99))
        exports.append(False)
        return 0

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 1
    assert upstream.load_hook_state()["session-a"]["offset"] == 10
    assert sender.paused()


def test_trace_saves_the_progress_after_the_export(data, upstream, monkeypatch):
    from tandem import content

    monkeypatch.setattr(content, "watch", lambda: [True])
    seen = {}

    def main():
        upstream.save_session_state(upstream.load_hook_state(), "session-a", upstream.SessionState(offset=99))
        seen["during"] = upstream.load_hook_state().get("session-a")
        return 0

    monkeypatch.setattr(upstream, "main", main)
    assert content.trace() == 0
    assert seen["during"] is None
    assert upstream.load_hook_state()["session-a"]["offset"] == 99


def test_flush_drains_then_shuts_down(upstream):
    from tandem import content

    calls = []

    class Client:
        def flush(self):
            calls.append("flush")

        def shutdown(self):
            calls.append("shutdown")

    content.flush(Client())
    content.flush(None)
    assert calls == ["flush", "shutdown"]


def test_skip_moves_the_content_channel_forward(stats, upstream, transcript):
    from tandem import content

    path = transcript(1, 2)
    state = stats.collect("session-a", path, upstream.SessionState(), final=False).state
    content.skip("session-a", path, state)
    key = content.key("session-a", path)
    skipped = upstream.get_session_state(upstream.load_hook_state(), key)
    assert (skipped.offset, skipped.turn_numbers, skipped.open_turn) == (state.offset, state.turn_numbers, {})

    transcript(3)
    turns, after = upstream.get_new_turns_from_transcript(path, skipped, {}, session_id="session-a")
    assert turns == []
    assert after.turn_numbers["user-3"] == 3

    content.skip("session-a", path, upstream.SessionState())
    assert upstream.get_session_state(upstream.load_hook_state(), key).offset == state.offset
