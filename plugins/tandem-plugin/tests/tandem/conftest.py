import json
import logging
from datetime import timedelta
from pathlib import Path

import pytest


@pytest.fixture
def upstream(hook_module, tmp_path, monkeypatch):
    import langfuse_hook

    folder = tmp_path / "langfuse"
    monkeypatch.setattr(langfuse_hook, "STATE_DIR", folder)
    monkeypatch.setattr(langfuse_hook, "STATE_FILE", folder / "langfuse_state.json")
    monkeypatch.setattr(langfuse_hook, "LOCK_FILE", folder / "langfuse_state.lock")
    monkeypatch.setattr(langfuse_hook, "LOG_FILE", folder / "langfuse_hook.log")
    for name in ("Langfuse", "flush_and_shutdown_langfuse_client", "build_session_history", "emit_turn_observations", "read_new_jsonl", "save_session_state", "_start_backdated", "read_subagent_jsonl"):
        monkeypatch.setattr(langfuse_hook, name, getattr(langfuse_hook, name))
    return langfuse_hook


@pytest.fixture(autouse=True)
def address(monkeypatch):
    from tandem import config

    monkeypatch.setattr(config, "GATEWAY", "https://tandem.example.com")


@pytest.fixture(autouse=True)
def surface(monkeypatch):
    from tandem import config

    for name in ("CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ORIGIN", "CLAUDE_PLUGIN_OPTION_TANDEM_KEY"):
        monkeypatch.delenv(name, raising=False)
    monkeypatch.setattr(config, "CLOUD", False)
    monkeypatch.setattr(config, "ACCOUNT", "")
    monkeypatch.setitem(config.MANIFEST["userConfig"]["TANDEM_KEY"], "default", "")


@pytest.fixture(autouse=True)
def vault(monkeypatch):
    import keyring
    from tandem import config

    values = {}
    monkeypatch.setattr(keyring, "get_password", lambda service, username: values.get((service, username)))
    monkeypatch.setattr(keyring, "set_password", lambda service, username, password: values.__setitem__((service, username), password))
    config.token.cache_clear()
    yield values
    config.token.cache_clear()


@pytest.fixture
def data(tmp_path, monkeypatch):
    from tandem import config, content, progress, sender

    folder = tmp_path / "data"
    monkeypatch.setattr(config, "DATA", folder)
    monkeypatch.setattr(config, "CACHE", folder / "config.json")
    monkeypatch.setattr(content, "UPLOADS", folder / "uploads")
    monkeypatch.setattr(progress, "FOLDER", folder / "state")
    monkeypatch.setattr(sender, "HALT", folder / "halt")
    monkeypatch.setattr(sender, "PAUSE", folder / "pause")
    monkeypatch.setattr(sender, "OUTBOX", folder / "outbox")
    content.queue.cache_clear()
    yield folder
    content.queue.cache_clear()


@pytest.fixture
def labels():
    from tandem import labels

    labels.labels.cache_clear()
    yield labels
    labels.labels.cache_clear()


@pytest.fixture
def stats(upstream, labels, monkeypatch):
    from tandem import stats

    monkeypatch.setattr(stats, "WINDOW", timedelta(days=36500))
    monkeypatch.setattr(labels, "repository", lambda cwd: "")
    return stats


@pytest.fixture
def log():
    return logging.LoggerAdapter(logging.getLogger("tandem-test"), {"hook": "test", "session": "test"})


@pytest.fixture
def transcript(tmp_path):
    path = tmp_path / "projects" / "session-a.jsonl"
    path.parent.mkdir(parents=True)
    path.touch()

    def append(*numbers: int, session: str = "session-a") -> Path:
        with path.open("a", encoding="utf-8") as handle:
            for number in numbers:
                for row in conversation(session, number):
                    handle.write(json.dumps(row) + "\n")
        return path

    return append


def conversation(session: str, number: int) -> list[dict]:
    return [
        {
            "type": "user",
            "uuid": f"user-{number}",
            "sessionId": session,
            "timestamp": f"2026-11-30T09:{number:02d}:00.000Z",
            "cwd": "/work/tandem",
            "version": "2.1.300",
            "message": {"role": "user", "content": f"question {number}"},
        },
        {
            "type": "assistant",
            "uuid": f"assistant-{number}",
            "sessionId": session,
            "timestamp": f"2026-11-30T09:{number:02d}:05.000Z",
            "message": {
                "id": f"message-{number}",
                "role": "assistant",
                "model": "claude-test",
                "content": [{"type": "text", "text": f"answer {number}"}],
                "usage": {"input_tokens": 3, "output_tokens": 4, "cache_creation": {"ephemeral_1h_input_tokens": 7}},
            },
        },
    ]
