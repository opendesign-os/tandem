import contextlib
import hashlib
import json
import logging
import os
import subprocess
import sys
import time
from collections import Counter
from collections.abc import Callable, Sequence
from contextvars import ContextVar
from functools import cache
from pathlib import Path
from typing import Any

import langfuse_hook as upstream
from diskcache import Index

from tandem import background, config, progress, redaction, sender, transcripts

TIMEOUT = 900
WAIT = 30.0
DRAIN = 5.0
PACE = 3.0
CHUNK = 2 * 1024 * 1024
LIMIT = 10 * 1024 * 1024
SEED: ContextVar[str] = ContextVar("seed", default="")
UPLOADS = config.DATA / "uploads"
TUNING = {
    "LANGFUSE_FLUSH_AT": "64",
    "OTEL_BSP_MAX_QUEUE_SIZE": "65536",
    "LANGFUSE_OTEL_COMPRESSION": "gzip",
    "LANGFUSE_OTEL_MAX_BATCH_SIZE_BYTES": str(LIMIT),
    "LANGFUSE_TIMEOUT": "70",
    "LANGFUSE_MEDIA_UPLOAD_THREAD_COUNT": "8",
}


@cache
def queue() -> Index:
    return Index(str(UPLOADS))


def sync(session: str, transcript: Path, state: upstream.SessionState, log: logging.LoggerAdapter, *, upload: bool, final: bool) -> bool:
    if upload:
        return launch(session, transcript, log, final=final)
    if UPLOADS.exists():
        queue().pop(session, None)
    with progress.locked("langfuse", WAIT) as acquired:
        if not acquired:
            log.info("content busy, skipped")
            return False
        skip(session, transcript, state)
        return True


def launch(session: str, transcript: Path, log: logging.LoggerAdapter, *, final: bool) -> bool:
    queue()[session] = {"transcript_path": str(transcript), "final": final, "stamp": time.time_ns()}
    return wake(log)


def resume(log: logging.LoggerAdapter) -> None:
    if len(queue()):
        wake(log)


def wake(log: logging.LoggerAdapter) -> bool:
    with progress.locked("langfuse", 0) as free:
        running = not free
    if running:
        return True
    return background.detach("drain", {}, log)


def drain(token: str, log: logging.LoggerAdapter) -> None:
    wait = DRAIN
    while True:
        with progress.locked("langfuse", wait) as acquired:
            if not acquired:
                log.info("drain busy, skipped")
                return
            if not upload(token, log):
                return
        if not len(queue()):
            return
        wait = 0


def upload(token: str, log: logging.LoggerAdapter) -> bool:
    pending = queue()
    slow: set[str] = set()
    again = False
    while not sender.paused() and not sender.halted(token):
        try:
            session, item = pending.peekitem(last=False)
        except KeyError:
            return True
        if session in slow:
            if slow.issuperset(pending):
                return False
            behind(pending, session)
            continue
        transcript = Path(item["transcript_path"])
        left = unread(session, transcript)
        whole = left <= CHUNK
        sent = send(session, transcript, log, final=item["final"] and whole)
        if sent and not whole and unread(session, transcript) >= left:
            log.info("content stalled session=%s", session[-8:])
            sent = False
        with pending.transact():
            current = pending.pop(session, None)
            if current is not None and (not sent or not whole or current["stamp"] != item["stamp"]):
                pending[session] = current
        if sent is None:
            if again:
                return False
            slow.add(session)
            log.info("content session=%s timed out, the others go first", session[-8:])
        elif not sent:
            return False
        again = sent is None
        if len(pending):
            time.sleep(PACE)
    return False


def behind(pending: Index, session: str) -> None:
    with pending.transact():
        current = pending.pop(session, None)
        if current is not None:
            pending[session] = current


def unread(session: str, transcript: Path) -> int:
    try:
        size = transcript.stat().st_size
    except OSError:
        return 0
    return size - upstream.get_session_state(upstream.load_hook_state(), key(session, transcript)).offset


def key(session: str, transcript: Path) -> str:
    _, path = upstream.extract_session_id_and_transcript_path({"session_id": session, "transcript_path": str(transcript)})
    return upstream.get_session_state_key(session, str(path or transcript))


def send(session: str, transcript: Path, log: logging.LoggerAdapter, *, final: bool) -> bool | None:
    payload = {"session_id": session, "transcript_path": str(transcript), "hook_event_name": "SessionEnd" if final else "Stop"}
    try:
        result = subprocess.run(
            [sys.executable, str(background.HOOK), "trace"],
            input=json.dumps(payload),
            text=True,
            env={**os.environ, **TUNING, "CC_LANGFUSE_TRACE_SEED": session, "PYTHONUTF8": "1"},
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=TIMEOUT,
            creationflags=background.HIDDEN,
            check=False,
        )
    except subprocess.TimeoutExpired:
        log.info("content failed=TimeoutExpired")
        return None
    except OSError as error:
        log.info("content failed=%s", type(error).__name__)
        return False
    log.info("content exit=%d final=%s", result.returncode, final)
    return result.returncode == 0


def trace() -> int:
    exports = watch()
    saves: list[tuple[str, upstream.SessionState]] = []
    save = upstream.save_session_state
    read = upstream.read_subagent_jsonl
    upstream.Langfuse = Client
    upstream.flush_and_shutdown_langfuse_client = flush
    upstream.build_session_history = lambda *arguments: None
    upstream.emit_turn_observations = delta(upstream.emit_turn_observations)
    upstream.read_new_jsonl = bounded(upstream.read_new_jsonl)
    upstream.save_session_state = lambda states, slot, state: saves.append((slot, state))
    upstream._start_backdated = seeded(upstream._start_backdated)
    upstream.read_subagent_jsonl = lambda path: transcripts.own(path, read(path))
    code = upstream.main()
    if not all(exports):
        sender.fail()
        return 1
    for slot, state in saves:
        save(upstream.load_hook_state(), slot, state)
    return code


def delta(emit: Callable[..., Any]) -> Callable[..., Any]:
    def call(*arguments: Any, **keywords: Any) -> Any:
        return emit(*arguments, **keywords | {"history_prefix": None})

    return call


def seeded(start: Callable[..., Any]) -> Callable[..., Any]:
    counts: Counter[str] = Counter()

    def call(langfuse: Any, **keywords: Any) -> Any:
        generator = getattr(langfuse._otel_tracer, "id_generator", None)
        if generator is not None and not isinstance(generator, Stable):
            langfuse._otel_tracer.id_generator = Stable(generator)
        parent = keywords.get("parent_otel_span")
        metadata = keywords.get("metadata") or {}
        identity = json.dumps(
            [
                keywords.get("forced_trace_id") or (parent.get_span_context().trace_id if parent is not None else ""),
                keywords["name"],
                keywords["as_type"],
                str(keywords.get("start_time")),
                metadata.get("tool_id"),
                metadata.get("assistant_index"),
            ],
            default=str,
        )
        counts[identity] += 1
        token = SEED.set(f"{identity}#{counts[identity]}")
        try:
            return start(langfuse, **keywords)
        finally:
            SEED.reset(token)

    return call


class Client(upstream.Langfuse):
    def __init__(self, **keywords: Any) -> None:
        super().__init__(**keywords, mask=redaction.redact)


class Stable:
    def __init__(self, fallback: Any) -> None:
        self.fallback = fallback

    def generate_span_id(self) -> int:
        seed = SEED.get()
        if not seed:
            return self.fallback.generate_span_id()
        return int.from_bytes(hashlib.sha256(seed.encode()).digest()[:8], "big") or 1

    def generate_trace_id(self) -> int:
        return self.fallback.generate_trace_id()

    def is_trace_id_random(self) -> bool:
        return self.fallback.is_trace_id_random()


def bounded(read: Callable[[Path, upstream.SessionState], Any]) -> Callable[[Path, upstream.SessionState], Any]:
    def call(transcript: Path, state: upstream.SessionState) -> Any:
        try:
            if transcript.stat().st_size - state.offset <= CHUNK:
                return read(transcript, state)
            with transcript.open("rb") as file:
                file.seek(state.offset)
                data = bytearray(file.read(CHUNK))
                for line in iter(file.readline, b""):
                    if data.endswith(b"\n") and opens(line, transcript.stem):
                        break
                    data += line
        except OSError:
            return read(transcript, state)
        *lines, state.buffer = (state.buffer + data.decode("utf-8", errors="replace")).split("\n")
        state.offset += len(data)
        rows = []
        for line in lines:
            with contextlib.suppress(ValueError):
                if line.strip():
                    rows.append(json.loads(line))
        return rows, state

    return call


def opens(line: bytes, session: str) -> bool:
    try:
        row = json.loads(line)
    except ValueError:
        return False
    return (
        isinstance(row, dict)
        and upstream.get_user_or_assistant_role_from_row(row) == "user"
        and not row.get("isMeta")
        and not upstream.is_tool_result(row)
        and not upstream.is_task_notification_row(row)
        and not upstream.is_interrupted_turn_row(row)
        and not upstream.is_row_from_another_session(row, session)
    )


def watch() -> list[bool]:
    from opentelemetry.exporter.otlp.proto.common.trace_encoder import encode_spans
    from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
    from opentelemetry.sdk.trace.export import SpanExportResult

    exports: list[bool] = []
    export = OTLPSpanExporter.export

    def record(exporter: OTLPSpanExporter, spans: Sequence[Any]) -> SpanExportResult:
        sent = False
        try:
            sent = ship(list(spans), lambda part: export(exporter, part) is SpanExportResult.SUCCESS, lambda part: encode_spans(part).ByteSize())
        finally:
            exports.append(sent)
        return SpanExportResult.SUCCESS if sent else SpanExportResult.FAILURE

    OTLPSpanExporter.export = record
    return exports


def ship(spans: list[Any], send: Callable[[list[Any]], bool], size: Callable[[list[Any]], int]) -> bool:
    if send(spans):
        return True
    measured = size(spans)
    if measured <= LIMIT:
        return False
    if len(spans) == 1:
        upstream.info(f"dropped a span of {measured} bytes over the {LIMIT} byte limit")
        return True
    middle = len(spans) // 2
    return ship(spans[:middle], send, size) and ship(spans[middle:], send, size)


def flush(langfuse: object) -> None:
    if langfuse is None:
        return
    with contextlib.suppress(Exception):
        langfuse.flush()
    langfuse.shutdown()


def skip(session: str, transcript: Path, state: upstream.SessionState) -> None:
    slot = key(session, transcript)
    position = upstream.SessionState(
        offset=state.offset,
        buffer=state.buffer,
        turn_count=state.turn_count,
        turn_numbers=dict(state.turn_numbers),
    )
    states = upstream.load_hook_state()
    if upstream.get_session_state(states, slot).offset < position.offset:
        upstream.save_session_state(states, slot, position)
