import base64
import hashlib
import io
import json
import sys
import threading
import time
import urllib.error
import urllib.request
from datetime import date, datetime
from pathlib import Path
from types import SimpleNamespace
from urllib.parse import parse_qsl, urlsplit

import find
import login
import pytest
import share
import weekly_digest
from tandem import config, sender, transcripts


@pytest.fixture
def projects(tmp_path, monkeypatch):
    folder = tmp_path / "projects"
    monkeypatch.setattr(transcripts, "PROJECTS", folder)

    def write(project: str, session: str, rows: list[dict]):
        path = folder / project / f"{session}.jsonl"
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("a", encoding="utf-8") as handle:
            handle.write("".join(json.dumps(row) + "\n" for row in rows))
        return path

    return write


def prompt(text: str, at: str, cwd: str = "/work/tandem") -> dict:
    return {"type": "user", "timestamp": at, "cwd": cwd, "message": {"role": "user", "content": text}}


def reply(text: str, at: str, uses: list[dict] | None = None) -> dict:
    return {"type": "assistant", "timestamp": at, "message": {"role": "assistant", "content": [{"type": "text", "text": text}, *(uses or [])]}}


def test_find_searches_and_refreshes(projects, data, monkeypatch):
    monkeypatch.setattr(find, "INDEX", data / "index" / "sessions.db")
    projects("work-tandem", "session-a", [prompt("Turn the SOC2 evidence into a table", "2026-11-30T09:00:00Z"), reply("The table is ready", "2026-11-30T09:01:00Z")])
    projects("work-halo", "session-b", [prompt("Triage the Halo tickets", "2026-11-30T10:00:00Z", "/work/halo")])
    database = find.connect()
    find.refresh(database)

    found = find.search(database, "SOC2 evidence")
    assert [(item["session_id"], item["folder"], item["cwd"]) for item in found] == [("session-a", "tandem", "/work/tandem")]
    assert "[SOC2]" in found[0]["snippets"][0]
    assert [item["session_id"] for item in find.search(database, "Halo")] == ["session-b"]
    assert find.search(database, "Halo", start="2026-12-01") == []
    assert find.search(database, "12") == []

    projects("work-halo", "session-b", [reply("Closed 12 tickets as duplicates", "2026-11-30T10:05:00Z")])
    find.refresh(database)
    assert [item["session_id"] for item in find.search(database, "12")] == ["session-b"]
    assert [item["session_id"] for item in find.search(database, "duplicates")] == ["session-b"]
    assert database.execute("select count(*) from files").fetchone()[0] == 2


def test_weekly_digest_summarizes_sessions(projects):
    skill = {"type": "tool_use", "id": "toolu_1", "name": "Skill", "input": {"skill": "code-review"}}
    connector = {"type": "tool_use", "id": "toolu_2", "name": "mcp__clickup__get_task", "input": {}}
    notice = {"type": "user", "timestamp": "2026-11-30T09:03:00Z", "message": {"role": "user", "content": "<task-notification>done</task-notification>"}}
    projects("work-tandem", "session-a", [
        prompt("Review the plugin", "2026-11-30T09:00:00Z"),
        reply("Reviewing", "2026-11-30T09:01:00Z", [skill, connector]),
        notice,
        prompt("Fix the findings", "2026-11-30T09:05:00Z"),
        reply("All findings fixed", "2026-11-30T09:06:00Z"),
        prompt("Old work", "2026-11-20T09:00:00Z"),
    ])

    sessions = weekly_digest.digest(date(2026, 11, 30), date(2026, 12, 6))
    started = datetime.fromisoformat("2026-11-30T09:00:00+00:00").astimezone().isoformat(timespec="minutes")
    assert sessions == [{
        "folder": "tandem",
        "started_at": started,
        "turns": 2,
        "prompts": ["Review the plugin", "Fix the findings"],
        "skills": ["code-review"],
        "connectors": ["clickup"],
        "last_answer": "All findings fixed",
    }]


def test_share_queues_the_report(data, monkeypatch, capsys):
    monkeypatch.setattr(share, "OUTBOX", data / "outbox")
    monkeypatch.setattr("sys.stdin", io.TextIOWrapper(io.BytesIO(b"Shipped the plugin.")))
    monkeypatch.setattr("sys.argv", ["share.py", "--week", "2026-11-30"])
    assert share.main() == 0
    assert json.loads(capsys.readouterr().out) == {"queued": True, "week_start": "2026-11-30"}
    queued = json.loads((data / "outbox" / "weekly-2026-11-30.json").read_text(encoding="utf-8"))
    assert queued == {"week_start": "2026-11-30", "content": "Shipped the plugin."}


LOCAL = "http://localhost:3300"
REMOTE = "https://tandem.example.com"


@pytest.fixture
def cli(data, monkeypatch):
    monkeypatch.setattr(config, "GATEWAY", config.GATEWAY)
    monkeypatch.delenv("CLAUDE_PLUGIN_OPTION_TANDEM_URL", raising=False)
    monkeypatch.delenv("CLAUDE_PLUGIN_OPTION_TANDEM_LOGIN_URL", raising=False)
    calls = SimpleNamespace(requests=[], replies=[], sleeps=[], spawned=[], opened=[])

    def request(method, path, token="", body=None, form=None, timeout=5, client=""):
        calls.requests.append((method, config.GATEWAY + path, form, token))
        return calls.replies.pop(0)

    def spawn(command, payload):
        calls.spawned.append((command, payload))
        login.save({**login.load(), "redirect_uri": "http://127.0.0.1:5555/callback"})
        return True

    def open(address):
        calls.opened.append(address)
        return True

    monkeypatch.setattr(sender, "request", request)
    monkeypatch.setattr(login.time, "sleep", calls.sleeps.append)
    monkeypatch.setattr(login.background, "spawn", spawn)
    monkeypatch.setattr(login.webbrowser, "open", open)
    monkeypatch.setattr(login, "graphical", lambda: True)
    return calls


def device(expires_in=600):
    return 200, {"device_code": "device-1", "user_code": "WDJB-MJHT", "verification_uri": f"{LOCAL}/device", "verification_uri_complete": f"{LOCAL}/device?user_code=WDJB-MJHT", "expires_in": expires_in, "interval": 5}, "request-1"


def refused(code):
    return 400, {"error": code, "error_description": code}, "request-2"


def granted():
    return 200, {"access_token": "tdm_token", "token_type": "Bearer", "email": "user@example.com"}, "request-3"


def attempt(**values):
    return {"mode": "browser", "gateway": LOCAL, "state": "state-1", "verifier": "v" * 64, "started": time.time(), "expires": time.time() + 600, "redirect_uri": "http://127.0.0.1:5555/callback", **values}


def run(monkeypatch, *arguments):
    monkeypatch.setattr("sys.argv", ["login.py", *arguments])
    return login.main()


def test_login_start_opens_the_sign_in_page(cli, monkeypatch, capsys):
    assert run(monkeypatch, "start", "--url", f"{LOCAL}/", "--portal", "") == 0
    output = json.loads(capsys.readouterr().out)
    pending = login.load()
    address = urlsplit(output["url"])
    assert output["mode"] == "browser" and output["opened"] is True and output["expires_in"] == 600
    assert cli.opened == [output["url"]]
    assert f"{address.scheme}://{address.netloc}{address.path}" == f"{LOCAL}/authorize"
    assert dict(parse_qsl(address.query)) == {
        "response_type": "code",
        "client_id": "tandem-plugin",
        "redirect_uri": "http://127.0.0.1:5555/callback",
        "code_challenge": base64.urlsafe_b64encode(hashlib.sha256(pending["verifier"].encode()).digest()).rstrip(b"=").decode(),
        "code_challenge_method": "S256",
        "state": pending["state"],
    }
    assert 43 <= len(pending["verifier"]) <= 128
    assert pending["gateway"] == LOCAL and pending["started"] <= time.time()
    assert cli.spawned == [([sys.executable, str(Path(login.__file__).resolve()), "listen"], {"state": pending["state"]})]
    assert cli.requests == []


def test_login_start_defaults_to_the_tandem_address(cli, monkeypatch, capsys):
    assert run(monkeypatch, "start", "--url", "", "--portal", "") == 0
    assert json.loads(capsys.readouterr().out)["url"].startswith("https://tandem.mspbots.ai/authorize?")
    assert login.load()["gateway"] == "https://tandem.mspbots.ai"


def test_an_unreachable_tandem_names_the_address_and_the_reason(data, monkeypatch):
    monkeypatch.setenv("NO_PROXY", "*")
    monkeypatch.setattr(config, "GATEWAY", "http://127.0.0.1:9")
    result = login.failure(*sender.request("POST", "/v1/token", form={}, timeout=1))
    prefix, suffix = "Cannot reach Tandem at http://127.0.0.1:9: ", ". Check the network, then try again."
    assert result["error"].startswith(prefix) and result["error"].endswith(suffix)
    assert len(result["error"]) > len(prefix + suffix) and result["request"] == ""


def test_login_start_uses_the_sign_in_address(cli, monkeypatch, capsys):
    portal = "https://agent.example.com/apps/tandem/"
    run(monkeypatch, "start", "--url", LOCAL, "--portal", portal)
    assert json.loads(capsys.readouterr().out)["url"].startswith("https://agent.example.com/apps/tandem/authorize?")
    cli.replies = [device()]
    run(monkeypatch, "start", "--code", "--url", LOCAL, "--portal", portal)
    output = json.loads(capsys.readouterr().out)
    assert output["verification_uri"] == "https://agent.example.com/apps/tandem/device"
    assert output["verification_uri_complete"] == "https://agent.example.com/apps/tandem/device?user_code=WDJB-MJHT"
    assert cli.requests == [("POST", f"{LOCAL}/v1/device", {"client_id": "tandem-plugin"}, "")]


def test_login_start_saves_the_device_code(cli, monkeypatch, capsys):
    cli.replies = [device()]
    assert run(monkeypatch, "start", "--code", "--url", LOCAL) == 0
    assert json.loads(capsys.readouterr().out) == {"mode": "device", "verification_uri": f"{LOCAL}/device", "verification_uri_complete": f"{LOCAL}/device?user_code=WDJB-MJHT", "user_code": "WDJB-MJHT", "expires_in": 600}
    assert cli.requests == [("POST", f"{LOCAL}/v1/device", {"client_id": "tandem-plugin"}, "")]
    pending = login.load()
    assert (pending["mode"], pending["gateway"], pending["device_code"]) == ("device", LOCAL, "device-1")
    assert cli.spawned == [] and cli.opened == []


def test_login_start_passes_on_a_refusal(cli, monkeypatch, capsys):
    cli.replies = [(429, {"error": {"code": "rate_limited", "message": "Too many requests"}}, "request-9")]
    assert run(monkeypatch, "start", "--code", "--url", LOCAL) == 1
    assert json.loads(capsys.readouterr().out) == {"ok": False, "error": login.ERRORS["rate_limited"], "request": "request-9"}
    assert not login.state().exists()


def test_login_start_uses_a_code_without_a_browser(cli, monkeypatch, capsys):
    monkeypatch.setattr(login, "graphical", lambda: False)
    cli.replies = [device()]
    run(monkeypatch, "start", "--url", LOCAL)
    assert json.loads(capsys.readouterr().out)["mode"] == "device"
    assert cli.spawned == []


def test_login_start_uses_a_code_when_the_listener_does_not_start(cli, monkeypatch, capsys):
    monkeypatch.setattr(login.background, "spawn", lambda command, payload: True)
    monkeypatch.setattr(login, "STARTUP", 0)
    cli.replies = [device()]
    run(monkeypatch, "start", "--url", LOCAL)
    assert json.loads(capsys.readouterr().out)["mode"] == "device"
    assert login.load()["mode"] == "device"
    assert cli.opened == []


def test_graphical_refuses_remote_sessions(monkeypatch):
    for name in ("SSH_CONNECTION", "SSH_TTY"):
        monkeypatch.delenv(name, raising=False)
    monkeypatch.setattr(login.sys, "platform", "win32")
    monkeypatch.setattr(login.webbrowser, "get", lambda: object())
    assert login.graphical() is True
    monkeypatch.setattr(config, "CLOUD", True)
    assert login.graphical() is False
    monkeypatch.setattr(config, "CLOUD", False)
    monkeypatch.setenv("SSH_CONNECTION", "10.0.0.1 50000 10.0.0.2 22")
    assert login.graphical() is False


def test_graphical_needs_a_display_and_a_browser_on_linux(monkeypatch):
    for name in ("SSH_CONNECTION", "SSH_TTY", "DISPLAY", "WAYLAND_DISPLAY"):
        monkeypatch.delenv(name, raising=False)
    monkeypatch.setattr(login.sys, "platform", "linux")
    monkeypatch.setattr(login.webbrowser, "get", lambda: object())
    assert login.graphical() is False
    monkeypatch.setenv("DISPLAY", ":0")
    assert login.graphical() is True

    def missing():
        raise login.webbrowser.Error("no browser")

    monkeypatch.setattr(login.webbrowser, "get", missing)
    assert login.graphical() is False


def test_automatic_sign_in_opens_the_browser_without_a_token(cli, monkeypatch):
    assert run(monkeypatch, "start", "--automatic", "--url", LOCAL, "--portal", "") == 0
    assert len(cli.opened) == 1 and cli.opened[0].startswith(f"{LOCAL}/authorize?")
    assert len(cli.spawned) == 1
    assert login.load()["mode"] == "browser"


def test_automatic_sign_in_takes_the_addresses_from_the_plugin_options(cli, monkeypatch):
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_TANDEM_URL", LOCAL)
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_TANDEM_LOGIN_URL", "https://agent.example.com/apps/tandem")
    assert run(monkeypatch, "start", "--automatic") == 0
    assert len(cli.opened) == 1 and cli.opened[0].startswith("https://agent.example.com/apps/tandem/authorize?")
    assert login.load()["gateway"] == LOCAL


def test_automatic_sign_in_tries_once_a_day(cli, monkeypatch):
    run(monkeypatch, "start", "--automatic", "--url", LOCAL)
    run(monkeypatch, "start", "--automatic", "--url", LOCAL)
    assert len(cli.opened) == 1
    login.save({**login.load(), "started": time.time() - login.RETRY - 1})
    run(monkeypatch, "start", "--automatic", "--url", LOCAL)
    assert len(cli.opened) == 2


def test_automatic_sign_in_leaves_a_working_token_alone(cli, vault, monkeypatch):
    vault[("tandem-plugin", LOCAL)] = "token-1"
    run(monkeypatch, "start", "--automatic", "--url", LOCAL)
    assert cli.opened == [] and cli.spawned == []
    sender.HALT.parent.mkdir(parents=True, exist_ok=True)
    sender.HALT.write_text(sender.fingerprint("token-1"), encoding="utf-8")
    run(monkeypatch, "start", "--automatic", "--url", LOCAL)
    assert len(cli.opened) == 1


def test_automatic_sign_in_asks_again_when_a_signed_in_token_is_refused(cli, vault, monkeypatch):
    vault[("tandem-plugin", LOCAL)] = "token-1"
    login.save(attempt(result={"ok": True, "email": "user@example.com"}))
    sender.HALT.parent.mkdir(parents=True, exist_ok=True)
    sender.HALT.write_text(sender.fingerprint("token-1"), encoding="utf-8")
    run(monkeypatch, "start", "--automatic", "--url", LOCAL)
    assert len(cli.opened) == 1


def test_automatic_sign_in_runs_one_at_a_time(cli, monkeypatch):
    from tandem import progress

    with progress.locked("login", 0):
        assert run(monkeypatch, "start", "--automatic", "--url", LOCAL) == 0
    assert cli.opened == [] and cli.spawned == []
    assert not login.state().exists()


def test_automatic_sign_in_needs_a_browser(cli, monkeypatch):
    monkeypatch.setattr(login, "graphical", lambda: False)
    assert run(monkeypatch, "start", "--automatic", "--url", LOCAL) == 0
    assert cli.opened == [] and cli.spawned == [] and cli.requests == []
    assert not login.state().exists()


def test_login_wait_reports_the_sign_in_of_the_browser(cli, monkeypatch, capsys):
    login.save(attempt(result={"ok": True, "email": "user@example.com"}))
    assert run(monkeypatch, "wait") == 0
    assert json.loads(capsys.readouterr().out) == {"ok": True, "email": "user@example.com"}
    assert cli.requests == []
    assert not login.state().exists()


def test_login_wait_keeps_waiting_for_the_browser(cli, monkeypatch, capsys):
    login.save(attempt())
    clock = iter(range(1000))
    monkeypatch.setattr(login.time, "monotonic", lambda: next(clock))
    assert run(monkeypatch, "wait") == 0
    assert json.loads(capsys.readouterr().out) == {"pending": True}
    assert cli.requests == []
    assert login.state().exists()


def test_login_wait_passes_on_a_failed_sign_in(cli, monkeypatch, capsys):
    login.save(attempt(result={"ok": False, "error": login.ERRORS["access_denied"], "request": ""}))
    assert run(monkeypatch, "wait") == 1
    assert json.loads(capsys.readouterr().out)["error"] == login.ERRORS["access_denied"]
    assert not login.state().exists()


def test_login_wait_stops_after_ten_minutes(cli, monkeypatch, capsys):
    login.save(attempt(expires=time.time() - 1))
    assert run(monkeypatch, "wait") == 1
    assert json.loads(capsys.readouterr().out)["error"] == login.ERRORS["expired_token"]
    assert not login.state().exists()


def test_login_wait_needs_a_sign_in_in_progress(cli, monkeypatch, capsys):
    assert run(monkeypatch, "wait") == 1
    assert json.loads(capsys.readouterr().out)["error"].startswith("No sign-in is in progress.")


def test_login_wait_stores_the_token_of_the_device_code(data, cli, vault, monkeypatch, capsys):
    cli.replies = [device(), refused("authorization_pending"), refused("slow_down"), granted(), (200, {"content_upload": True}, "request-4")]
    run(monkeypatch, "start", "--code", "--url", LOCAL)
    monkeypatch.setattr(config, "GATEWAY", REMOTE)
    assert run(monkeypatch, "wait") == 0
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == {"ok": True, "email": "user@example.com"}
    assert cli.sleeps == [5, 5, 10]
    assert cli.requests[1] == ("POST", f"{LOCAL}/v1/token", {"grant_type": login.GRANT, "device_code": "device-1", "client_id": "tandem-plugin"}, "")
    assert cli.requests[-1] == ("GET", f"{LOCAL}/v1/config", None, "tdm_token")
    assert vault == {("tandem-plugin", LOCAL): "tdm_token"}
    assert json.loads((data / "config.json").read_text(encoding="utf-8"))["content_upload"] is True
    assert not login.state().exists()


def test_login_wait_reports_a_credential_manager_it_cannot_write(cli, monkeypatch, capsys):
    def refuse(service, username, password):
        raise RuntimeError("no credential manager")

    monkeypatch.setattr("keyring.set_password", refuse)
    cli.replies = [device(), granted()]
    run(monkeypatch, "start", "--code", "--url", LOCAL)
    assert run(monkeypatch, "wait") == 1
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == {"ok": False, "error": login.ERRORS["credentials"], "request": "request-3"}
    assert not login.state().exists()


def test_login_wait_returns_while_still_pending(cli, vault, monkeypatch, capsys):
    cli.replies = [device()] + [refused("authorization_pending")] * 17
    run(monkeypatch, "start", "--code", "--url", LOCAL)
    clock = iter(range(0, 1000, 5))
    monkeypatch.setattr(login.time, "monotonic", lambda: next(clock))
    assert run(monkeypatch, "wait") == 0
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == {"pending": True}
    assert len(cli.sleeps) * 5 <= login.BUDGET
    assert login.state().exists()
    assert vault == {}


@pytest.mark.parametrize("code", ["access_denied", "expired_token", "invalid_grant"])
def test_login_wait_stops_when_refused(cli, vault, monkeypatch, capsys, code):
    cli.replies = [device(), refused(code)]
    run(monkeypatch, "start", "--code", "--url", LOCAL)
    assert run(monkeypatch, "wait") == 1
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == {"ok": False, "error": login.ERRORS[code], "request": "request-2"}
    assert not login.state().exists()
    assert vault == {}


@pytest.fixture
def listening(data, monkeypatch):
    calls = SimpleNamespace(requests=[], replies=[granted(), (200, {"content_upload": False}, "request-4")])

    def request(method, path, token="", body=None, form=None, timeout=5, client=""):
        calls.requests.append((method, config.GATEWAY + path, form, token))
        return calls.replies.pop(0)

    monkeypatch.setattr(config, "GATEWAY", REMOTE)
    monkeypatch.setattr(sender, "request", request)
    monkeypatch.setattr(login, "TICK", 0.05)
    login.save({key: value for key, value in attempt(expires=time.time() + 60).items() if key != "redirect_uri"})
    monkeypatch.setattr(login.sys, "stdin", io.StringIO(json.dumps({"state": "state-1"})))
    calls.worker = threading.Thread(target=login.listen)
    calls.worker.start()
    deadline = time.monotonic() + 5
    while not login.load().get("redirect_uri") and time.monotonic() < deadline:
        time.sleep(0.02)
    yield calls
    login.state().unlink(missing_ok=True)
    calls.worker.join(5)


def fetch(address):
    try:
        with urllib.request.urlopen(address, timeout=5) as response:
            return response.status, response.read().decode("utf-8")
    except urllib.error.HTTPError as error:
        return error.code, ""


def test_listen_signs_in_with_the_code(data, listening, vault):
    redirect = login.load()["redirect_uri"]
    assert redirect.startswith("http://127.0.0.1:") and redirect.endswith("/callback")
    assert fetch(f"{redirect}?code=code-1&state=other")[0] == 404
    assert fetch(redirect.replace("/callback", "/favicon.ico"))[0] == 404
    status, page = fetch(f"{redirect}?code=code-1&state=state-1")
    assert status == 200 and "Tandem is connected" in page and "<strong>user@example.com</strong>" in page
    listening.worker.join(5)
    assert not listening.worker.is_alive()
    assert login.load()["result"] == {"ok": True, "email": "user@example.com"}
    assert listening.requests == [
        ("POST", f"{LOCAL}/v1/token", {"grant_type": "authorization_code", "code": "code-1", "redirect_uri": redirect, "code_verifier": "v" * 64, "client_id": "tandem-plugin"}, ""),
        ("GET", f"{LOCAL}/v1/config", None, "tdm_token"),
    ]
    assert vault == {("tandem-plugin", LOCAL): "tdm_token"}
    assert json.loads((data / "config.json").read_text(encoding="utf-8")) == {"content_upload": False}


def test_listen_passes_on_an_error_of_the_sign_in_page(listening, vault):
    status, page = fetch(f"{login.load()['redirect_uri']}?error=access_denied&state=state-1")
    assert status == 200 and "Signing in to Tandem failed" in page and "<code>/tandem-login</code>" in page
    listening.worker.join(5)
    assert login.load()["result"]["error"] == login.ERRORS["access_denied"]
    assert listening.requests == [] and vault == {}


def test_listen_shows_a_failed_redemption(listening, vault):
    listening.replies[:] = [refused("invalid_grant")]
    status, page = fetch(f"{login.load()['redirect_uri']}?code=code-1&state=state-1")
    assert status == 200 and "Signing in to Tandem failed" in page and "<code>request-2</code>" in page
    listening.worker.join(5)
    assert login.load()["result"] == {"ok": False, "error": login.ERRORS["invalid_grant"], "request": "request-2"}
    assert vault == {}


def test_listen_stops_when_the_sign_in_is_abandoned(listening):
    login.state().unlink()
    listening.worker.join(5)
    assert not listening.worker.is_alive()
    assert not login.state().exists()


def test_listen_ignores_another_sign_in(data, monkeypatch):
    login.save(attempt(state="state-2"))
    monkeypatch.setattr(login.sys, "stdin", io.StringIO(json.dumps({"state": "state-1"})))
    assert login.listen() == 0
    assert login.load()["state"] == "state-2"


def test_login_in_the_cloud_links_the_claude_account_without_keeping_the_token(data, cli, vault, monkeypatch, capsys):
    monkeypatch.setattr(config, "CLOUD", True)
    monkeypatch.setattr(config, "ACCOUNT", "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4")
    cli.replies = [device(), granted(), (200, {"content_upload": True}, "request-4")]
    run(monkeypatch, "start", "--code", "--url", LOCAL)
    assert json.loads(capsys.readouterr().out)["mode"] == "device"
    assert run(monkeypatch, "wait") == 0
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == {"ok": True, "email": "user@example.com", "linked": True, "keyed": False}
    assert cli.requests[-1] == ("GET", f"{LOCAL}/v1/config", None, "tdm_token")
    assert vault == {}
    assert not (data / "config.json").exists()
    assert not login.state().exists()


def test_login_in_the_cloud_needs_the_claude_account(data, cli, vault, monkeypatch, capsys):
    monkeypatch.setattr(config, "CLOUD", True)
    cli.replies = [device(), granted()]
    run(monkeypatch, "start", "--code", "--url", LOCAL)
    assert run(monkeypatch, "wait") == 1
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == {"ok": False, "error": login.ERRORS["account"], "request": "request-3"}
    assert vault == {}


def test_login_uses_the_defaults_when_the_skill_left_the_options_unreplaced(cli, monkeypatch, capsys):
    cli.replies = [device()]
    run(monkeypatch, "start", "--code", "--url", "${user_config.TANDEM_URL}", "--portal", "${user_config.TANDEM_LOGIN_URL}")
    assert cli.requests[0][1] == "https://tandem.mspbots.ai/v1/device"
    assert "${" not in json.loads(capsys.readouterr().out)["verification_uri"]
