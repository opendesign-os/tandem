import json
import os
import re
import subprocess
from collections.abc import Iterable
from functools import cache
from pathlib import Path, PureWindowsPath
from typing import Any
from urllib.parse import urlsplit

from tandem import config

TIMEOUT = 2


@cache
def labels(cwd: Any) -> dict[str, str]:
    if not isinstance(cwd, str) or not cwd:
        return {}
    values = {"repository": repository(cwd), "folder": folder(cwd), "project": project(cwd)}
    return {key: value for key, value in values.items() if value}


def source(entrypoint: Any = None) -> dict[str, str]:
    values = {
        "runtime": "cloud" if config.CLOUD else "local",
        "entrypoint": str(entrypoint or os.environ.get("CLAUDE_CODE_ENTRYPOINT") or "")[:64],
        "origin": os.environ.get("CLAUDE_CODE_SESSION_ORIGIN", "")[:64],
    }
    return {key: value for key, value in values.items() if value}


def excluded(rules: Iterable[dict[str, str]], values: dict[str, str]) -> bool:
    return any(all(key in values and like(pattern, values[key]) for key, pattern in rule.items()) for rule in rules)


def like(pattern: str, value: str) -> bool:
    return re.fullmatch(".*".join(map(re.escape, pattern.split("*"))), value, re.IGNORECASE | re.DOTALL) is not None


def repository(cwd: str) -> str:
    try:
        result = subprocess.run(
            ["git", "-C", cwd, "config", "--get-regexp", r"^remote\..*\.url$"],
            capture_output=True,
            encoding="utf-8",
            errors="replace",
            timeout=TIMEOUT,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
            check=False,
        )
    except (OSError, ValueError, subprocess.TimeoutExpired):
        return ""
    if result.returncode != 0:
        return ""
    remotes: dict[str, str] = {}
    for line in result.stdout.splitlines():
        key, _, url = line.partition(" ")
        remotes.setdefault(key, url)
    return normalize(remotes.get("remote.origin.url") or next(iter(remotes.values()), ""))


def normalize(url: str) -> str:
    if "://" in url:
        try:
            parts = urlsplit(url)
        except ValueError:
            return ""
        host = parts.hostname if parts.scheme != "file" else ""
        path = parts.path
    else:
        head, colon, path = url.partition(":")
        host = head.rpartition("@")[2] if colon and "/" not in head and not PureWindowsPath(url).drive else ""
    if not host:
        return ""
    return f"{host}/{path.strip('/')}".lower().removesuffix(".git").rstrip("/")[:256]


def folder(cwd: Any) -> str:
    if not isinstance(cwd, str) or not cwd:
        return ""
    path = Path(cwd)
    return "(home)" if path == Path.home() else path.name[:128]


def project(cwd: str) -> str:
    path = Path(cwd)
    for directory in (path, *path.parents):
        try:
            value = json.loads((directory / ".tandem.json").read_bytes())
        except FileNotFoundError:
            continue
        except (OSError, ValueError):
            return ""
        name = value.get("project") if isinstance(value, dict) else None
        return name.strip()[:128] if isinstance(name, str) else ""
    return ""
