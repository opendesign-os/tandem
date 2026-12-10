import json
import os
import re
from dataclasses import dataclass
from functools import cache
from pathlib import Path

PLUGIN = "tandem-plugin"
ROOT = Path(__file__).resolve().parents[2]
MANIFEST = json.loads((ROOT / ".claude-plugin" / "plugin.json").read_text(encoding="utf-8"))
VERSION = MANIFEST["version"]
CLAUDE = Path(os.environ.get("CLAUDE_CONFIG_DIR") or Path.home() / ".claude")
DATA = Path(os.environ.get("CLAUDE_PLUGIN_DATA") or CLAUDE / "plugins" / "data" / "tandem-plugin-mspbots")
CACHE = DATA / "config.json"
CLOUD = os.environ.get("CLAUDE_CODE_REMOTE") == "true"
ACCOUNT = os.environ.get("CLAUDE_CODE_ACCOUNT_UUID", "").strip().lower()
ACCOUNT = ACCOUNT if re.fullmatch(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", ACCOUNT) else ""
PLACEHOLDER = "cloud"


@dataclass(frozen=True)
class Settings:
    token: str
    upload: bool
    debug: bool
    limit: int
    images: bool
    exclusions: tuple[dict[str, str], ...] = ()


def option(name: str) -> str:
    return os.environ.get(f"CLAUDE_PLUGIN_OPTION_{name}") or str(MANIFEST["userConfig"][name]["default"])


def gateway(value: str) -> str:
    value = value.strip().rstrip("/")
    return f"https://{value}" if value and "://" not in value else value


GATEWAY = gateway(option("TANDEM_URL"))


@cache
def token() -> str:
    import keyring

    try:
        return keyring.get_password(PLUGIN, GATEWAY) or ""
    except Exception:
        return ""


def credential() -> str:
    return (option("TANDEM_KEY").strip() or PLACEHOLDER) if CLOUD else token()


def store(value: str) -> None:
    import keyring

    keyring.set_password(PLUGIN, GATEWAY, value)
    token.cache_clear()


def remote() -> dict:
    try:
        value = json.loads(CACHE.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return value if isinstance(value, dict) else {}


def remember(values: dict) -> None:
    CACHE.parent.mkdir(parents=True, exist_ok=True)
    CACHE.write_text(json.dumps(values), encoding="utf-8")


def rules(value: object) -> tuple[dict[str, str], ...]:
    if not isinstance(value, list):
        return ()
    return tuple(rule for rule in value if isinstance(rule, dict) and all(isinstance(key, str) and isinstance(item, str) for key, item in rule.items()))


def load() -> Settings:
    server = remote()
    limit = server.get("max_chars")
    enabled = server.get("content_upload") is True if CLOUD else server.get("content_upload") is not False
    return Settings(
        token=credential(),
        upload=enabled and option("CONTENT_UPLOAD").lower() != "false",
        debug=option("TANDEM_DEBUG").lower() == "true",
        limit=limit if isinstance(limit, int) and limit >= 0 else 0,
        images=server.get("capture_images") is not False,
        exclusions=rules(server.get("exclusions")),
    )
