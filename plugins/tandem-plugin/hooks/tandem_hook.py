#!/usr/bin/env python3
# /// script
# requires-python = ">=3.12"
# dependencies = [
#   "langfuse>=4.7,<5",
#   "keyring>=25.7,<26",
#   "diskcache>=5.6,<6",
#   "regex>=2024.11",
# ]
# ///
import json
import os
import sys

from tandem import background, config, log

PARENTS = ("CC_LANGFUSE_TRACEPARENT", "CC_LANGFUSE_PARENT_TRACE_ID", "CC_LANGFUSE_PARENT_SPAN_ID")


def prepare(settings: config.Settings) -> None:
    for name in PARENTS:
        os.environ.pop(name, None)
    os.environ.update(
        LANGFUSE_BASE_URL=f"{config.GATEWAY}/lf",
        LANGFUSE_PUBLIC_KEY=config.ACCOUNT if config.CLOUD and config.ACCOUNT else "tandem",
        LANGFUSE_SECRET_KEY=settings.token,
        CC_LANGFUSE_MAX_CHARS=str(settings.limit or sys.maxsize),
        CC_LANGFUSE_CAPTURE_IMAGES="true" if settings.images else "false",
        LANGFUSE_MEDIA_UPLOAD_ENABLED="true" if settings.images else "false",
        CC_LANGFUSE_CAPTURE_SKILL_CONTENT="false",
        CC_LANGFUSE_STATE_DIR=str(config.DATA / "langfuse"),
        CC_LANGFUSE_DEBUG="true" if settings.debug else "false",
    )


def parse(raw: str) -> dict:
    try:
        value = json.loads(raw) if raw.strip() else {}
    except ValueError:
        return {}
    return value if isinstance(value, dict) else {}


def main(arguments: list[str]) -> int:
    command = arguments[0] if arguments else ""
    if command == "trace":
        from tandem import content

        return content.trace()
    settings = config.load()
    if not settings.token and command != "--selftest":
        if command == "session-start":
            background.login(log.logger(command, "", settings.debug))
        return 0
    prepare(settings)
    payload = {} if command == "--selftest" else parse(sys.stdin.buffer.read().decode("utf-8", errors="replace"))
    logger = log.logger(command, str(payload.get("session_id") or ""), settings.debug)
    if command == "session-end" and background.detach("finish", payload, logger):
        return 0
    from tandem import flow

    if command == "--selftest":
        return flow.selftest(settings)
    try:
        flow.handle(command, payload, settings, logger)
    except Exception:
        logger.exception("hook failed")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
