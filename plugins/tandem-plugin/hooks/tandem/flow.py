import json
import logging
import sys
import time
from pathlib import Path

import langfuse_hook as upstream

from tandem import (
    background,
    config,
    content,
    labels,
    progress,
    sender,
    stats,
    transcripts,
)
from tandem.config import Settings

QUOTA = 500
WAIT = 3.0
LINGER = 60.0
IDLE = 3600


def track(
    session: str,
    transcript: Path,
    settings: Settings,
    log: logging.LoggerAdapter,
    *,
    quota: int = QUOTA,
    extra: list[dict] | None = None,
    final: bool = False,
    wait: float = WAIT,
    hint: list | None = None,
) -> int:
    with progress.locked(session, wait) as acquired:
        if not acquired:
            log.info("locked session=%s, skipped", session[-8:])
            return 0
        record = progress.read(session)
        hints = record.setdefault("hints", {})
        state = upstream.get_session_state({"stats": record["stats"]}, "stats")
        events: list[dict] = []
        if transcript.is_file():
            reading = stats.collect(session, transcript, state, final=final, hints=hints)
            events, state = reading.events, reading.state
            opened = state.open_turn.get("user_row_uuid") if hint and isinstance(state.open_turn, dict) else None
            if opened:
                hints.setdefault(str(opened), hint)
            record["client"] = reading.client or record["client"]
            if reading.dropped:
                log.info("dropped=%d older than 30 days", reading.dropped)
        fresh = events + (extra or [])
        kept = [event for event in fresh if not labels.excluded(settings.exclusions, event.get("labels") or {})]
        if len(kept) < len(fresh):
            record["excluded"] = True
            log.info("excluded=%d", len(fresh) - len(kept))
        holder: dict = {}
        upstream.update_session_state(holder, "stats", state)
        record.update(stats=holder["stats"], transcript_path=str(transcript), queue=record["queue"] + kept, closed=final, ended=False)
        progress.write(session, record)
        if sender.halted(settings.token):
            return 0
        sent = sender.deliver(settings.token, record["queue"][:quota], log, client=record["client"]) if quota > 0 else 0
        record["queue"] = record["queue"][sent:]
        upload = settings.upload and not record.get("excluded")
        done = not transcript.is_file() or (not record["queue"] and content.sync(session, transcript, state, log, upload=upload, final=final))
        record["ended"] = final and done and not record["queue"]
        progress.write(session, record)
        return sent


def pending(session: str) -> tuple[Path, bool] | None:
    record = progress.read(session)
    transcript = Path(str(record.get("transcript_path") or ""))
    try:
        modified = transcript.stat().st_mtime
        saved = progress.path(session).stat().st_mtime
    except OSError:
        return (transcript, True) if record["queue"] else None
    final = bool(record.get("closed")) or time.time() - modified > IDLE
    if record["queue"] or modified > saved or (final and not record.get("ended")):
        return transcript, final
    return None


def backfill(token: str, log: logging.LoggerAdapter) -> None:
    marker = config.DATA / "backfill"
    mark = sender.fingerprint(token)
    try:
        if marker.read_text(encoding="utf-8") == mark:
            return
    except OSError:
        pass
    cutoff = time.time() - stats.WINDOW.total_seconds()
    count = 0
    for transcript in transcripts.files():
        try:
            recent = transcript.stat().st_mtime >= cutoff
        except OSError:
            continue
        if recent and not progress.path(transcript.stem).exists():
            progress.write(transcript.stem, {**progress.read(transcript.stem), "transcript_path": str(transcript)})
            count += 1
    marker.parent.mkdir(parents=True, exist_ok=True)
    marker.write_text(mark, encoding="utf-8")
    log.info("backfill sessions=%d", count)


def start(payload: dict, settings: Settings, log: logging.LoggerAdapter) -> None:
    status, body, request_id = sender.request("GET", "/v1/config", token=settings.token)
    log.info("config status=%d request=%s", status, request_id)
    if status == 200:
        config.remember(body)
        settings = config.load()
    elif status == 401 and not config.CLOUD:
        background.login(log)
    progress.prune(stats.WINDOW.total_seconds())
    session = str(payload.get("session_id") or "")
    quota = QUOTA
    if session:
        transcript = Path(str(payload.get("transcript_path") or ""))
        quota -= track(session, transcript, settings, log, quota=quota, extra=[stats.boundary(session, "start", payload)])
    if not config.CLOUD:
        backfill(settings.token, log)
        for other in progress.sessions():
            found = None if other == session else pending(other)
            if found is not None:
                transcript, final = found
                quota -= track(other, transcript, settings, log, quota=quota, final=final, wait=0)
    if settings.upload and not sender.halted(settings.token):
        content.resume(log)
    sender.share(settings.token, log)


def report(payload: dict, settings: Settings, log: logging.LoggerAdapter, *, final: bool) -> None:
    session = str(payload.get("session_id") or "")
    if not session or not payload.get("transcript_path"):
        return
    extra = [stats.boundary(session, "end", payload)] if final else []
    hint = None if final else stats.hint(payload)
    track(session, Path(str(payload["transcript_path"])), settings, log, extra=extra, final=final, wait=LINGER if final else WAIT, hint=hint)
    sender.share(settings.token, log)


def handle(command: str, payload: dict, settings: Settings, log: logging.LoggerAdapter) -> None:
    if command == "session-start":
        start(payload, settings, log)
    elif command == "stop":
        report(payload, settings, log, final=False)
    elif command in ("session-end", "finish"):
        report(payload, settings, log, final=True)
    elif command == "drain":
        content.drain(settings.token, log)


def selftest(settings: Settings) -> int:
    status, body, request_id = sender.request("GET", "/v1/config", token=settings.token)
    if status == 200:
        config.remember(body)
    result = {
        "ok": status == 200,
        "token": bool(settings.token),
        "address": config.GATEWAY,
        "gateway": status,
        "python": sys.version.split()[0],
        "data": str(config.DATA),
        "request": request_id,
    }
    sys.stdout.reconfigure(encoding="utf-8")
    print(json.dumps(result))
    return 0 if result["ok"] else 1
