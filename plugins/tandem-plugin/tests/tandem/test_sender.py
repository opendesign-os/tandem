import gzip
import json
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from types import SimpleNamespace

import pytest
from tandem import config, sender


@pytest.fixture
def gateway(data, monkeypatch):
    state = SimpleNamespace(calls=[], replies=[])

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            self.answer()

        def do_POST(self):
            self.answer()

        def answer(self):
            length = int(self.headers.get("Content-Length") or 0)
            raw = self.rfile.read(length) if length else b""
            if raw and self.headers.get("Content-Encoding") == "gzip":
                raw = gzip.decompress(raw)
            body = json.loads(raw) if raw else None
            state.calls.append({"method": self.command, "path": self.path, "headers": dict(self.headers), "body": body})
            item = state.replies.pop(0) if state.replies else (200, {})
            status, reply, extra = item[0], item[1], item[2] if len(item) > 2 else {}
            payload = json.dumps(reply).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.send_header("X-Request-Id", f"request-{len(state.calls)}")
            for name, value in extra.items():
                self.send_header(name, value)
            self.end_headers()
            self.wfile.write(payload)

        def log_message(self, *arguments):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    monkeypatch.setenv("NO_PROXY", "*")
    monkeypatch.setattr(config, "GATEWAY", f"http://127.0.0.1:{server.server_port}")
    yield state
    server.shutdown()
    server.server_close()


def events(count: int) -> list[dict]:
    return [{"event_id": f"session-a:{number}"} for number in range(1, count + 1)]


def test_request_returns_status_body_and_request_id(gateway):
    gateway.replies.append((200, {"content_upload": False}))
    assert sender.request("GET", "/v1/config", token="token-1", client="2.1.300") == (200, {"content_upload": False}, "request-1")
    headers = gateway.calls[0]["headers"]
    assert headers["Authorization"] == "Bearer token-1"
    assert headers["User-Agent"] == f"tandem-plugin/{sender.VERSION} claude-code/2.1.300"
    sender.request("GET", "/v1/config", token="token-1")
    assert gateway.calls[1]["headers"]["User-Agent"] == f"tandem-plugin/{sender.VERSION}"


def test_unauthorized_token_halts_until_accepted_again(gateway):
    gateway.replies.append((401, {"error": {"code": "token_revoked", "message": "Revoked"}}))
    status, body, _ = sender.request("POST", "/v1/events", token="token-1", body={"events": []})
    assert (status, body["error"]["code"]) == (401, "token_revoked")
    assert sender.halted("token-1")
    assert not sender.halted("token-2")
    sender.request("GET", "/v1/config", token="token-1")
    assert not sender.halted("token-1")


def test_unreachable_gateway(data, monkeypatch):
    monkeypatch.setenv("NO_PROXY", "*")
    monkeypatch.setattr(config, "GATEWAY", "http://127.0.0.1:9")
    status, body, request_id = sender.request("GET", "/v1/config", token="token-1", timeout=1)
    assert (status, body["error"]["code"], request_id) == (0, "unreachable", "")
    assert body["error"]["message"]


def test_batches_respect_count_and_size(monkeypatch):
    monkeypatch.setattr(sender, "BATCH", 2)
    assert [len(batch) for batch in sender.batches(events(5))] == [2, 2, 1]
    monkeypatch.setattr(sender, "SIZE", 30)
    assert [len(batch) for batch in sender.batches(events(3))] == [1, 1, 1]


def test_too_large_batches_are_split(gateway, log):
    gateway.replies.extend([(413, {}), (200, {"accepted": 2}), (200, {"accepted": 2})])
    assert sender.deliver("token-1", events(4), log, client="2.1.300") == 4
    assert [len(call["body"]["events"]) for call in gateway.calls] == [4, 2, 2]
    assert set(gateway.calls[0]["body"]) == {"events"}


def test_server_errors_stop_delivery(gateway, log, monkeypatch):
    monkeypatch.setattr(sender, "BATCH", 2)
    gateway.replies.extend([(200, {}), (503, {})])
    assert sender.deliver("token-1", events(4), log, client="") == 2


def test_rejected_batches_are_dropped(gateway, log):
    gateway.replies.append((400, {"error": {"code": "invalid_request", "message": "Bad"}}))
    assert sender.deliver("token-1", events(1), log, client="") == 1


def test_share_sends_the_outbox(gateway, log):
    sender.OUTBOX.mkdir(parents=True)
    for week in ("2026-11-23", "2026-11-30"):
        (sender.OUTBOX / f"weekly-{week}.json").write_text(json.dumps({"week_start": week, "content": "Done."}), encoding="utf-8")
    gateway.replies.extend([(200, {}), (200, {"manager": True})])
    sender.share("token-1", log)
    assert [call["path"] for call in gateway.calls] == ["/v1/shares", "/v1/shares"]
    assert list(sender.OUTBOX.iterdir()) == []


def test_share_backs_off_on_server_errors(gateway, log):
    sender.OUTBOX.mkdir(parents=True)
    for week in ("2026-11-23", "2026-11-30"):
        (sender.OUTBOX / f"weekly-{week}.json").write_text(json.dumps({"week_start": week, "content": "Done."}), encoding="utf-8")
    gateway.replies.append((503, {}))
    sender.share("token-1", log)
    assert [call["path"] for call in gateway.calls] == ["/v1/shares"]
    assert sorted(item.name for item in sender.OUTBOX.iterdir()) == ["weekly-2026-11-23.json", "weekly-2026-11-30.json"]
    assert sender.paused()


def test_request_compresses_json_bodies(gateway):
    sender.request("POST", "/v1/events", token="token-1", body={"events": events(2)})
    assert gateway.calls[0]["headers"]["Content-Encoding"] == "gzip"
    assert [event["event_id"] for event in gateway.calls[0]["body"]["events"]] == ["session-a:1", "session-a:2"]


def test_transient_errors_back_off_and_hold_delivery(gateway, log):
    gateway.replies.append((503, {}))
    assert sender.deliver("token-1", events(1), log, client="") == 0
    assert sender.paused()
    assert sender.deliver("token-1", events(1), log, client="") == 0
    assert len(gateway.calls) == 1


def test_retry_after_sets_the_pause(gateway):
    gateway.replies.append((429, {}, {"Retry-After": "120"}))
    sender.request("POST", "/v1/events", token="token-1", body={"events": events(1)})
    assert 110 < sender.pause()[0] - time.time() <= 120


def test_success_clears_an_expired_pause(gateway):
    sender.PAUSE.parent.mkdir(parents=True, exist_ok=True)
    sender.PAUSE.write_text(json.dumps([time.time() - 1, 4]), encoding="utf-8")
    assert not sender.paused()
    sender.request("GET", "/v1/config", token="token-1")
    assert not sender.PAUSE.exists()


def test_recover_keeps_a_live_pause(data):
    sender.fail(120)
    sender.recover()
    assert sender.PAUSE.exists()


def test_share_waits_while_halted(gateway, log):
    sender.OUTBOX.mkdir(parents=True)
    (sender.OUTBOX / "weekly-2026-11-30.json").write_text(json.dumps({"week_start": "2026-11-30", "content": "Done."}), encoding="utf-8")
    sender.HALT.parent.mkdir(parents=True, exist_ok=True)
    sender.HALT.write_text(sender.fingerprint("token-1"), encoding="utf-8")
    sender.share("token-1", log)
    assert gateway.calls == []


def test_requests_name_the_claude_account_when_claude_code_gives_one(gateway, monkeypatch):
    sender.request("GET", "/v1/config", token="token-1")
    monkeypatch.setattr(config, "ACCOUNT", "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4")
    sender.request("GET", "/v1/config", token="token-1")
    headers = [{name.lower(): value for name, value in call["headers"].items()} for call in gateway.calls]
    assert "x-claude-account-uuid" not in headers[0]
    assert headers[1]["x-claude-account-uuid"] == "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4"
