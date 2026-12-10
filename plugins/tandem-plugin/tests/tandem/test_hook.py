import io
import json
import logging
import os
import sys
from unittest import mock

import pytest
import tandem_hook
from tandem import config


@pytest.fixture
def quiet():
    yield
    base = logging.getLogger("tandem")
    for handler in list(base.handlers):
        base.removeHandler(handler)
        handler.close()


def test_without_a_token_the_hook_stays_silent(data, monkeypatch):
    from tandem import background

    monkeypatch.setattr(background, "login", lambda logger: pytest.fail("only a session start signs in"))
    with mock.patch.dict(os.environ):
        assert tandem_hook.main(["stop"]) == 0
        assert os.environ.get("LANGFUSE_BASE_URL") != config.GATEWAY + "/lf"
    assert not data.exists()


def test_a_session_start_without_a_token_signs_in(data, monkeypatch, quiet):
    from tandem import background, flow, log

    calls = []
    monkeypatch.setattr(log, "DATA", data)
    monkeypatch.setattr(background, "login", lambda logger: calls.append(logger) or True)
    monkeypatch.setattr(flow, "handle", lambda command, payload, settings, logger: pytest.fail("nothing is reported without a token"))
    with mock.patch.dict(os.environ):
        assert tandem_hook.main(["session-start"]) == 0
        assert os.environ.get("LANGFUSE_BASE_URL") != config.GATEWAY + "/lf"
    assert len(calls) == 1


def test_payload_is_read_as_utf8(data, upstream, monkeypatch, quiet):
    from tandem import flow, log

    seen = []
    config.store("token-1")
    monkeypatch.setattr(log, "DATA", data)
    monkeypatch.setattr(flow, "handle", lambda command, payload, settings, logger: seen.append((command, payload)))
    payload = {"session_id": "session-a", "transcript_path": "C:/Users/Zoë/.claude/projects/work/session-a.jsonl"}
    raw = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    monkeypatch.setattr("sys.stdin", io.TextIOWrapper(io.BytesIO(raw), encoding="cp1252"))
    with mock.patch.dict(os.environ):
        assert tandem_hook.main(["stop"]) == 0
    assert seen == [("stop", payload)]


@pytest.mark.parametrize(("detached", "handled"), [(True, []), (False, ["session-end"])])
def test_session_end_finishes_in_the_background(data, upstream, monkeypatch, quiet, detached, handled):
    from tandem import background, flow, log

    calls, seen = [], []
    config.store("token-1")
    monkeypatch.setattr(log, "DATA", data)
    monkeypatch.setattr(background, "detach", lambda command, payload, logger: calls.append((command, payload)) or detached)
    monkeypatch.setattr(flow, "handle", lambda command, payload, settings, logger: seen.append(command))
    payload = {"session_id": "session-a", "transcript_path": "session-a.jsonl"}
    monkeypatch.setattr("sys.stdin", io.TextIOWrapper(io.BytesIO(json.dumps(payload).encode("utf-8")), encoding="utf-8"))
    with mock.patch.dict(os.environ):
        assert tandem_hook.main(["session-end"]) == 0
    assert calls == [("finish", payload)]
    assert seen == handled


def test_trace_runs_on_the_environment_of_the_worker(monkeypatch):
    from tandem import content

    monkeypatch.setattr(config, "load", lambda: pytest.fail("the worker prepared the environment"))
    monkeypatch.setattr(content, "trace", lambda: 7)
    assert tandem_hook.main(["trace"]) == 7


def test_prepare_points_the_upstream_hook_at_the_gateway(data):
    settings = config.Settings(token="token-1", upload=True, debug=False, limit=5000, images=False)
    with mock.patch.dict(os.environ, {"CC_LANGFUSE_PARENT_TRACE_ID": "a" * 32, "CC_LANGFUSE_CAPTURE_SKILL_CONTENT": "true"}):
        tandem_hook.prepare(settings)
        assert os.environ["LANGFUSE_BASE_URL"] == config.GATEWAY + "/lf"
        assert (os.environ["LANGFUSE_PUBLIC_KEY"], os.environ["LANGFUSE_SECRET_KEY"]) == ("tandem", "token-1")
        assert "LANGFUSE_USER_ID" not in os.environ
        assert os.environ["CC_LANGFUSE_MAX_CHARS"] == "5000"
        assert (os.environ["CC_LANGFUSE_CAPTURE_IMAGES"], os.environ["LANGFUSE_MEDIA_UPLOAD_ENABLED"]) == ("false", "false")
        assert os.environ["CC_LANGFUSE_CAPTURE_SKILL_CONTENT"] == "false"
        assert os.environ["CC_LANGFUSE_STATE_DIR"] == str(data / "langfuse")
        assert "CC_LANGFUSE_PARENT_TRACE_ID" not in os.environ


def test_prepare_lifts_the_limit_when_truncation_is_off(data):
    settings = config.Settings(token="token-1", upload=True, debug=False, limit=0, images=True)
    with mock.patch.dict(os.environ):
        tandem_hook.prepare(settings)
        assert os.environ["CC_LANGFUSE_MAX_CHARS"] == str(sys.maxsize)


def test_parse_tolerates_bad_input():
    assert tandem_hook.parse("") == {}
    assert tandem_hook.parse("[1]") == {}
    assert tandem_hook.parse("{broken") == {}
    assert tandem_hook.parse('{"session_id": "session-a"}') == {"session_id": "session-a"}


def test_prepare_names_the_claude_account_to_the_gateway_in_the_cloud(data, monkeypatch):
    settings = config.Settings(token="key-1", upload=True, debug=False, limit=0, images=True)
    monkeypatch.setattr(config, "ACCOUNT", "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4")
    with mock.patch.dict(os.environ):
        tandem_hook.prepare(settings)
        assert os.environ["LANGFUSE_PUBLIC_KEY"] == "tandem"
        monkeypatch.setattr(config, "CLOUD", True)
        tandem_hook.prepare(settings)
        assert (os.environ["LANGFUSE_PUBLIC_KEY"], os.environ["LANGFUSE_SECRET_KEY"]) == ("d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4", "key-1")
