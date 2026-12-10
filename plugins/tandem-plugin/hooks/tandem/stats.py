from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from pathlib import Path
from typing import Any

import langfuse_hook as upstream

from tandem import labels, transcripts

CATEGORIES = {
    "Read": "read",
    "Grep": "read",
    "Glob": "read",
    "Edit": "edit",
    "Write": "edit",
    "NotebookEdit": "edit",
    "Bash": "shell",
    "PowerShell": "shell",
    "WebFetch": "web",
    "WebSearch": "web",
    "Skill": "skill",
    "Agent": "agent",
    "Task": "agent",
    "Workflow": "agent",
}
USAGE = {
    "input": "input",
    "output": "output",
    "cache_read_input_tokens": "cache_read",
    "input_cache_creation_5m": "cache_write_5m",
    "input_cache_creation_1h": "cache_write_1h",
    "cache_creation_input_tokens": "cache_write_5m",
}
EFFORTS = ("low", "medium", "high", "xhigh", "max")
SYNTHETIC = "<synthetic>"
TOOLS = 500
WINDOW = timedelta(days=30)


@dataclass(frozen=True)
class Reading:
    events: list[dict]
    dropped: int
    state: upstream.SessionState
    client: str


def moment(value: datetime) -> str:
    return value.astimezone(UTC).isoformat(timespec="milliseconds").replace("+00:00", "Z")


def tally(rows: list[dict], usage: dict[str, dict[str, int]], seen: set[str]) -> None:
    for row in latest(rows):
        identifier = upstream.get_message_id(row)
        if identifier:
            if identifier in seen:
                continue
            seen.add(identifier)
        details = upstream.get_usage_details_from_row(row)
        if not details:
            continue
        counts = usage.setdefault(upstream.get_model(row)[:64], dict.fromkeys(("input", "output", "cache_read", "cache_write_5m", "cache_write_1h"), 0))
        for source, target in USAGE.items():
            counts[target] += details.get(source, 0)


def latest(rows: list[dict]) -> list[dict]:
    messages: dict[str, dict] = {}
    for index, row in enumerate(rows):
        if upstream.get_user_or_assistant_role_from_row(row) == "assistant":
            messages[upstream.get_message_id(row) or f"row:{index}"] = row
    return list(messages.values())


def elapsed(start: Any, end: Any) -> int | None:
    first, last = upstream.parse_timestamp(start), upstream.parse_timestamp(end)
    return max(0, round((last - first).total_seconds() * 1000)) if first and last else None


def call(use: dict, result: Any, started: Any) -> dict:
    name = str(use.get("name") or "")
    connector = transcripts.server(name)
    category = "mcp" if connector else CATEGORIES.get(name, "other")
    item: dict[str, Any] = {"category": category, "ok": isinstance(result, dict) and result.get("is_error") is not True}
    if category == "mcp":
        item["server"] = connector[:128]
    elif category == "skill":
        item["skill"] = transcripts.skill(use)[:128]
    else:
        item["name"] = name[:128]
    finished = (result.get("final_timestamp") or result.get("timestamp")) if isinstance(result, dict) else None
    duration = elapsed(started, finished)
    if duration is not None:
        item["duration"] = duration
    return item


def agents(value: upstream.Turn, subagents: dict[str, dict], workflows: upstream.WorkflowAgentTranscriptsByRunId, usage: dict[str, dict[str, int]], seen: set[str]) -> int:
    count = 0
    visited: set[Path] = set()
    queue = [value.assistant_msgs]
    while queue:
        for row in queue.pop():
            for use in upstream.get_tool_use_blocks(upstream.get_content_from_row(row)):
                key = str(use.get("id") or "")
                if use.get("name") in ("Agent", "Task"):
                    count += 1
                    found = [subagents[key]] if key in subagents else []
                elif use.get("name") == "Workflow":
                    result = value.tool_results_by_id.get(key)
                    found = (workflows.get(result.get("workflow_run_id")) if isinstance(result, dict) else None) or []
                    count += len(found)
                else:
                    continue
                for agent in found:
                    if agent["path"] in visited:
                        continue
                    visited.add(agent["path"])
                    rows = transcripts.own(agent["path"], upstream.read_subagent_jsonl(agent["path"])) or []
                    tally(rows, usage, seen)
                    queue.append(rows)
    return count


def effort(messages: list[dict]) -> tuple[str | None, str | None]:
    fallback: tuple[str | None, str | None] = (None, None)
    for message in reversed(messages):
        level = next((message[key] for key in ("perTurnEffort", "effort") if message.get(key) in EFFORTS), None)
        if not level:
            continue
        body = message.get("message")
        model = str(body.get("model") or "") if isinstance(body, dict) else ""
        if model and model != SYNTHETIC:
            return level, model[:64]
        fallback = fallback if fallback[0] else (level, None)
    return fallback


def author(messages: list[dict]) -> str | None:
    for message in reversed(messages):
        body = message.get("message")
        model = str(body.get("model") or "") if isinstance(body, dict) else ""
        if model and model != SYNTHETIC:
            return model[:64]
    return None


def hint(payload: dict) -> list[str | None] | None:
    effort = payload.get("effort")
    level = effort.get("level") if isinstance(effort, dict) else None
    if level not in EFFORTS:
        return None
    model = payload.get("model")
    model = model.get("id") if isinstance(model, dict) else model
    return [level, model[:64] if isinstance(model, str) and model and model != SYNTHETIC else None]


def turn(session: str, number: int, value: upstream.Turn, subagents: dict[str, dict], workflows: upstream.WorkflowAgentTranscriptsByRunId, given: list | None = None) -> dict:
    usage: dict[str, dict[str, int]] = {}
    seen: set[str] = set()
    tally(value.assistant_msgs, usage, seen)
    tools: list[dict] = []
    commands: set[str] = set()
    for message in value.assistant_msgs:
        command = transcripts.command(message)
        if command and command not in commands:
            commands.add(command)
            tools.append({"category": "skill", "skill": command[:128], "ok": True})
        for use in upstream.get_tool_use_blocks(upstream.get_content_from_row(message)):
            key = str(use.get("id") or "")
            tools.append(call(use, value.tool_results_by_id.get(key), value.tool_use_timestamps_by_id.get(key)))
    spawned = agents(value, subagents, workflows, usage, seen)
    user = value.user_msg
    started = upstream.parse_timestamp(user)
    level, model = effort(value.assistant_msgs)
    if level is None and given:
        level, model = given[0], author(value.assistant_msgs) or given[1]
    event = {
        "type": "turn",
        "event_id": f"{session}:{number}",
        "session_id": session,
        "turn": number,
        "started_at": moment(started),
        "labels": {**labels.labels(user.get("cwd")), **labels.source(user.get("entrypoint"))},
        "effort": level,
        "model": model,
        "usage": [{"model": model, **counts} for model, counts in usage.items()],
        "tools": tools[:TOOLS],
        "subagents": spawned,
        "interrupted": any(upstream.is_interrupted_turn_row(row) for row in value.rows),
    }
    return {key: item for key, item in event.items() if item is not None}


def collect(session: str, transcript: Path, state: upstream.SessionState, *, final: bool, hints: dict | None = None, hint: list | None = None) -> Reading:
    subagents = upstream.get_subagent_transcripts_by_tool_use_id(transcript)
    workflows = upstream.WorkflowAgentTranscriptsByRunId(transcript)
    turns, state = upstream.get_new_turns_from_transcript(transcript, state, subagents, flush_deferred_agent_turns=final, session_id=session)
    ready = upstream.get_turns_to_emit(turns, state, flush_deferred_agent_turns=final)
    state.turn_count += len(ready)
    ended = ready[-1].user_msg.get("uuid") if final and ready else state.open_turn.get("user_row_uuid") if isinstance(state.open_turn, dict) else None
    if hint and ended and hints is not None:
        hints.setdefault(str(ended), hint)
    cutoff = datetime.now(UTC) - WINDOW
    events: list[dict] = []
    for value in ready:
        number = state.turn_numbers.get(str(value.user_msg.get("uuid")))
        started = upstream.parse_timestamp(value.user_msg)
        given = hints.pop(str(value.user_msg.get("uuid") or ""), None) if hints else None
        if number and started and started >= cutoff:
            events.append(turn(session, number, value, subagents, workflows, given))
    client = next((str(value.user_msg["version"]) for value in reversed(ready) if value.user_msg.get("version")), "")
    return Reading(events=events, dropped=len(ready) - len(events), state=state, client=client)


def boundary(session: str, phase: str, payload: dict) -> dict:
    now = datetime.now(UTC)
    event = {
        "type": "session",
        "event_id": f"{session}:{phase}:{round(now.timestamp() * 1000)}",
        "phase": phase,
        "session_id": session,
        "at": moment(now),
        "labels": {**labels.labels(payload.get("cwd")), **labels.source()},
    }
    return event
