#!/usr/bin/env python3
# /// script
# requires-python = ">=3.12"
# dependencies = [
#   "keyring>=25.7,<26",
# ]
# ///
import argparse
import base64
import hashlib
import html
import http.server
import json
import os
import secrets
import sys
import time
import urllib.parse
import webbrowser
from pathlib import Path
from string import Template

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hooks"))

from tandem import background, config, progress, sender

GRANT = "urn:ietf:params:oauth:grant-type:device_code"
BUDGET = 90
SLOWDOWN = 5
LIFETIME = 600
STARTUP = 5
TICK = 1
RETRY = 86400
ERRORS = {
    "access_denied": "The sign-in was denied on the Tandem website. Run /tandem-login again if that was a mistake.",
    "expired_token": "The sign-in expired after 10 minutes. Run /tandem-login again.",
    "invalid_grant": "The sign-in request is no longer valid. Run /tandem-login again.",
    "rate_limited": "Too many attempts. Try again in a few minutes.",
    "credentials": "The token cannot be saved in the credential manager of this computer. Run /tandem-login from a desktop session of your own account.",
    "account": "This session does not tell which claude.ai account it runs under, so the account cannot be linked. Run /tandem-login in a Claude Code session on your computer instead.",
}
PAGE = Template(
    """<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>$title · Tandem</title>
<style>
  :root { color-scheme: light dark; --page: #f4f5f7; --card: #ffffff; --text: #111827; --muted: #6b7280; --line: #e5e7eb; --tone: $tone; }
  @media (prefers-color-scheme: dark) { :root { --page: #0b0d12; --card: #151821; --text: #f3f4f6; --muted: #9ca3af; --line: #262a35; } }
  * { box-sizing: border-box; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px; background: var(--page); color: var(--text); font: 15px/1.6 system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif; }
  main { width: 100%; max-width: 440px; padding: 32px; border: 1px solid var(--line); border-radius: 16px; background: var(--card); box-shadow: 0 12px 32px rgb(0 0 0 / 0.06); }
  .mark { display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%; color: var(--tone); background: color-mix(in srgb, var(--tone) 14%, transparent); }
  h1 { margin: 20px 0 8px; font-size: 20px; line-height: 1.3; }
  p { margin: 0; color: var(--muted); overflow-wrap: anywhere; }
  strong { color: var(--text); font-weight: 600; }
  .hint { margin-top: 20px; padding-top: 16px; border-top: 1px solid var(--line); font-size: 13px; }
  code { padding: 1px 6px; border-radius: 6px; color: var(--text); background: color-mix(in srgb, var(--muted) 16%, transparent); font: 13px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
</style>
<main>
  <div class="mark">$icon</div>
  <h1>$title</h1>
  <p>$message</p>
  <p class="hint">$hint</p>
</main>
</html>
"""
)
CHECK = '<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg>'
CROSS = '<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12"/></svg>'


def reply(value: dict) -> int:
    print(json.dumps(value))
    return 0 if value.get("ok", True) else 1


def state() -> Path:
    return config.DATA / "login.json"


def load() -> dict:
    try:
        value = json.loads(state().read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return value if isinstance(value, dict) else {}


def save(value: dict) -> None:
    state().parent.mkdir(parents=True, exist_ok=True)
    draft = state().with_suffix(f".{os.getpid()}.tmp")
    draft.write_text(json.dumps(value), encoding="utf-8")
    os.replace(draft, state())


def failure(status: int, body: dict, request_id: str) -> dict:
    error = body.get("error")
    code = error if isinstance(error, str) else (error or {}).get("code", "")
    message = ERRORS.get(code, f"Signing in failed with HTTP {status}. Try again later.")
    if code == "unreachable":
        message = f"Cannot reach Tandem at {config.GATEWAY}: {error['message']}. Check the network, then try again."
    return {"ok": False, "error": message, "request": request_id}


def finish(status: int, body: dict, request_id: str) -> dict:
    if status != 200:
        return failure(status, body, request_id)
    if config.CLOUD:
        return link(body, request_id)
    try:
        config.store(body["access_token"])
    except Exception:
        return {"ok": False, "error": ERRORS["credentials"], "request": request_id}
    status, remote, _ = sender.request("GET", "/v1/config", token=body["access_token"], timeout=10)
    if status == 200:
        config.remember(remote)
    return {"ok": True, "email": body["email"]}


def link(body: dict, request_id: str) -> dict:
    if not config.ACCOUNT:
        return {"ok": False, "error": ERRORS["account"], "request": request_id}
    status, remote, request_id = sender.request("GET", "/v1/config", token=body["access_token"], timeout=10)
    if status != 200:
        return failure(status, remote, request_id)
    return {"ok": True, "email": body["email"], "linked": True, "keyed": bool(config.option("TANDEM_KEY").strip())}


def graphical() -> bool:
    if config.CLOUD or os.environ.get("SSH_CONNECTION") or os.environ.get("SSH_TTY"):
        return False
    if sys.platform.startswith("linux") and not (os.environ.get("DISPLAY") or os.environ.get("WAYLAND_DISPLAY")):
        return False
    try:
        webbrowser.get()
    except webbrowser.Error:
        return False
    return True


def challenge(verifier: str) -> str:
    return base64.urlsafe_b64encode(hashlib.sha256(verifier.encode("ascii")).digest()).rstrip(b"=").decode("ascii")


def callback(port: int) -> str:
    return f"http://127.0.0.1:{port}/callback"


def browser(portal: str) -> int | None:
    attempt = {"mode": "browser", "gateway": config.GATEWAY, "state": secrets.token_urlsafe(24), "verifier": secrets.token_urlsafe(48), "started": time.time(), "expires": time.time() + LIFETIME}
    save(attempt)
    if not background.spawn([sys.executable, str(Path(__file__).resolve()), "listen"], {"state": attempt["state"]}):
        return None
    deadline = time.monotonic() + STARTUP
    while not (redirect := load().get("redirect_uri")):
        if time.monotonic() >= deadline:
            return None
        time.sleep(0.1)
    query = {"response_type": "code", "client_id": config.PLUGIN, "redirect_uri": redirect, "code_challenge": challenge(attempt["verifier"]), "code_challenge_method": "S256", "state": attempt["state"]}
    address = f"{portal}/authorize?{urllib.parse.urlencode(query)}"
    return reply({"mode": "browser", "url": address, "opened": webbrowser.open(address), "expires_in": LIFETIME})


def device(portal: str) -> int:
    status, body, request_id = sender.request("POST", "/v1/device", form={"client_id": config.PLUGIN}, timeout=10)
    if status != 200:
        return reply(failure(status, body, request_id))
    save({"mode": "device", "gateway": config.GATEWAY, "device_code": body["device_code"], "interval": body["interval"], "started": time.time(), "expires": time.time() + body["expires_in"]})
    page = f"{portal}/device"
    return reply({"mode": "device", "verification_uri": page, "verification_uri_complete": f"{page}?{urllib.parse.urlencode({'user_code': body['user_code']})}", "user_code": body["user_code"], "expires_in": body["expires_in"]})


def start(portal: str, browse: bool) -> int:
    if browse and graphical():
        shown = browser(portal)
        if shown is not None:
            return shown
    return device(portal)


def automatic(portal: str) -> int:
    with progress.locked("login", 0) as free:
        if not free:
            return 0
        token, last = config.token(), load()
        recent = time.time() < last.get("started", 0) + RETRY and not last.get("result", {}).get("ok")
        if (token and not sender.halted(token)) or recent or not graphical():
            return 0
        browser(portal)
    return 0


def render(result: dict) -> str:
    if result["ok"]:
        message = f"Signed in as <strong>{html.escape(result['email'])}</strong>. Claude Code on this computer now reports to Tandem."
        return PAGE.substitute(tone="#16a34a", icon=CHECK, title="Tandem is connected", message=message, hint="You can close this tab and go back to Claude Code.")
    request = f"<br>Request ID: <code>{html.escape(result['request'])}</code>" if result.get("request") else ""
    hint = f"Run <code>/tandem-login</code> in Claude Code to try again.{request}"
    return PAGE.substitute(tone="#dc2626", icon=CROSS, title="Signing in to Tandem failed", message=html.escape(result["error"]), hint=hint)


def redeem(values: dict, redirect: str, verifier: str) -> dict:
    if values.get("error"):
        return failure(400, {"error": values["error"]}, "")
    form = {"grant_type": "authorization_code", "code": values["code"], "redirect_uri": redirect, "code_verifier": verifier, "client_id": config.PLUGIN}
    return finish(*sender.request("POST", "/v1/token", form=form, timeout=10))


def listen() -> int:
    wanted = json.loads(sys.stdin.read() or "{}").get("state")
    attempt = load()
    if not wanted or attempt.get("state") != wanted:
        return 0
    config.GATEWAY = attempt["gateway"]
    result: dict = {}

    class Callback(http.server.BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            target = urllib.parse.urlsplit(self.path)
            values = dict(urllib.parse.parse_qsl(target.query))
            if result or target.path != "/callback" or values.get("state") != wanted or not (values.get("code") or values.get("error")):
                self.send_error(404)
                return
            result.update(redeem(values, callback(self.server.server_port), attempt["verifier"]))
            page = render(result).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(page)))
            self.end_headers()
            self.wfile.write(page)

        def log_message(self, *arguments) -> None:
            pass

    try:
        server = http.server.HTTPServer(("127.0.0.1", 0), Callback)
    except OSError:
        return 0
    with server:
        current = load()
        if current.get("state") != wanted:
            return 0
        save({**current, "redirect_uri": callback(server.server_port)})
        server.timeout = TICK
        while not result and time.time() < attempt["expires"] and load().get("state") == wanted:
            server.handle_request()
    current = load()
    if result and current.get("state") == wanted:
        save({**current, "result": result})
    return 0


def poll(pending: dict, deadline: float) -> dict | None:
    while True:
        if time.monotonic() + pending["interval"] > deadline:
            save(pending)
            return None
        time.sleep(pending["interval"])
        status, body, request_id = sender.request("POST", "/v1/token", form={"grant_type": GRANT, "device_code": pending["device_code"], "client_id": config.PLUGIN}, timeout=10)
        code = body.get("error") if isinstance(body.get("error"), str) else ""
        if code == "slow_down":
            pending["interval"] += SLOWDOWN
        if status == 200 or code not in ("", "authorization_pending", "slow_down"):
            return finish(status, body, request_id)


def settle(pending: dict, deadline: float) -> dict | None:
    while "result" not in pending:
        if time.monotonic() + TICK > deadline or time.time() >= pending["expires"]:
            return None
        time.sleep(TICK)
        pending = load() or pending
    return pending["result"]


def wait() -> int:
    pending = load()
    if pending.get("mode") not in ("browser", "device"):
        return reply({"ok": False, "error": "No sign-in is in progress. Run /tandem-login again."})
    config.GATEWAY = pending["gateway"]
    result = (settle if pending["mode"] == "browser" else poll)(pending, time.monotonic() + BUDGET)
    if result is None:
        if time.time() < pending["expires"]:
            return reply({"pending": True})
        result = {"ok": False, "error": ERRORS["expired_token"]}
    state().unlink(missing_ok=True)
    return reply(result)


def given(value: str) -> str:
    return "" if "${" in value else value


def main() -> int:
    sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser()
    parser.add_argument("step", choices=("start", "wait", "listen"))
    parser.add_argument("--code", action="store_true")
    parser.add_argument("--automatic", action="store_true")
    parser.add_argument("--url", default="")
    parser.add_argument("--portal", default="")
    arguments = parser.parse_args()
    if arguments.step == "listen":
        return listen()
    if arguments.step == "wait":
        return wait()
    config.GATEWAY = config.gateway(given(arguments.url) or config.option("TANDEM_URL"))
    portal = config.gateway(given(arguments.portal) or config.option("TANDEM_LOGIN_URL") or config.GATEWAY)
    if arguments.automatic:
        return automatic(portal)
    return start(portal, not arguments.code)


if __name__ == "__main__":
    sys.exit(main())
