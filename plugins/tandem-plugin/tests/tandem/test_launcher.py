import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = """# /// script
# requires-python = ">=3.12"
# ///
import json
import sys

value = json.loads(sys.stdin.buffer.read().decode("utf-8"))
print(json.dumps({"payload": value, "arguments": sys.argv[1:]}))
sys.exit(3)
"""
PAYLOAD = {"cwd": "/Users/工作/项目", "prompt": "你好 ✓"}
WINDOWS = 'powershell.exe -NoProfile -ExecutionPolicy Bypass -File "<skill base directory>/../../hooks/uv.ps1"'
MACOS = '/bin/sh "<skill base directory>/../../hooks/uv.sh"'
RULES = "Bash(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), PowerShell(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), Bash(/bin/sh *uv.sh* run --quiet --script *)"


def test_every_event_has_a_windows_and_a_macos_launcher_and_only_session_start_installs():
    hooks = json.loads((ROOT / "hooks" / "hooks.json").read_text(encoding="utf-8"))["hooks"]
    for event, argument in (("SessionStart", "session-start"), ("Stop", "stop"), ("SessionEnd", "session-end")):
        windows, macos = hooks[event][0]["hooks"]
        install = ["install"] if event == "SessionStart" else []
        rest = [*install, "run", "--quiet", "--script", "${CLAUDE_PLUGIN_ROOT}/hooks/tandem_hook.py", argument]
        assert (windows["command"], windows["args"]) == ("powershell.exe", ["-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", "${CLAUDE_PLUGIN_ROOT}/hooks/uv.ps1", *rest])
        assert (macos["command"], macos["args"]) == ("/bin/sh", ["${CLAUDE_PLUGIN_ROOT}/hooks/uv.sh", *rest])
        assert windows["async"] and macos["async"]


def test_every_skill_command_runs_through_the_launcher_and_is_allowed():
    for skill in sorted((ROOT / "skills").glob("*/SKILL.md")):
        text = skill.read_text(encoding="utf-8")
        assert re.search(r"^allowed-tools: (.*)$", text, re.MULTILINE)[1] == RULES, skill
        assert f"on Windows replace `<launcher>` with `{WINDOWS}`, on macOS and Linux with `{MACOS}`." in text, skill
        commands = re.findall(r"^ *```\n *(.+)$", text, re.MULTILINE)
        assert commands
        for command in commands:
            assert command.strip().startswith("<launcher> run --quiet --script "), skill


def uv_folders() -> dict[str, str]:
    uv = shutil.which("uv")
    return {
        "UV_CACHE_DIR": subprocess.run([uv, "cache", "dir"], capture_output=True, text=True, check=True).stdout.strip(),
        "UV_PYTHON_INSTALL_DIR": subprocess.run([uv, "python", "dir"], capture_output=True, text=True, check=True).stdout.strip(),
    }


@pytest.fixture
def setup(tmp_path):
    folder = tmp_path / "插件"
    folder.mkdir()
    fixed = tmp_path / "fixed"
    launcher = folder / "uv.sh"
    source = (ROOT / "hooks" / "uv.sh").read_text(encoding="utf-8")
    assert "/opt/homebrew/bin /usr/local/bin" in source
    launcher.write_text(source.replace("/opt/homebrew/bin /usr/local/bin", f"{fixed}/homebrew {fixed}/local"), encoding="utf-8")
    script = folder / "echo.py"
    script.write_text(SCRIPT, encoding="utf-8")
    home = tmp_path / "home"
    home.mkdir()
    tools = tmp_path / "tools"
    tools.mkdir()
    environment = {key: value for key, value in os.environ.items() if not key.upper().startswith(("UV_", "XDG_", "CLAUDE_PLUGIN_DATA"))}
    environment.update(uv_folders(), HOME=str(home), PATH=os.pathsep.join([str(tools), "/usr/bin", "/bin"]))

    def launch(*arguments: str, data: Path | None = None) -> subprocess.CompletedProcess:
        extra = {"CLAUDE_PLUGIN_DATA": str(data)} if data else {}
        return subprocess.run(
            ["/bin/sh", str(launcher), *arguments],
            input=json.dumps(PAYLOAD, ensure_ascii=False).encode("utf-8"),
            capture_output=True,
            env={**environment, **extra},
            timeout=300,
            check=False,
        )

    return launch, script, home, tools, fixed


def link_uv(folder: Path) -> None:
    folder.mkdir(parents=True, exist_ok=True)
    (folder / "uv").symlink_to(shutil.which("uv"))


posix = pytest.mark.skipif(sys.platform == "win32" or not shutil.which("uv"), reason="the launcher is POSIX sh and needs uv")


@posix
def test_shell_launcher_finds_uv_off_the_path_and_passes_stdin_and_the_exit_code_through(setup):
    launch, script, home, _, fixed = setup
    arguments = ["stop", "--portal", "", "--query", 'say "hi" there', "--path", "/a b/", "--quote", 'a\\"b', "--folder", "工作 目录"]
    for folder in (home / ".local" / "bin", fixed / "homebrew"):
        link_uv(folder)
        result = launch("run", "--quiet", "--script", str(script), *arguments)
        assert result.returncode == 3, result.stderr
        assert json.loads(result.stdout.decode("utf-8")) == {"payload": PAYLOAD, "arguments": arguments}
        shutil.rmtree(folder)

    result = launch("run", "--quiet", "--script", str(script), "stop")
    assert (result.returncode, result.stdout) == (0, b"")


@posix
def test_shell_launcher_installs_uv_only_on_install_and_at_most_once_an_hour(setup, tmp_path):
    launch, script, home, tools, _ = setup
    data = tmp_path / "data"
    calls = tmp_path / "calls"
    installer = f'mkdir -p "$HOME/.local/bin" && ln -s "{shutil.which("uv")}" "$HOME/.local/bin/uv" && echo installed'
    curl = tools / "curl"
    curl.write_text(f"#!/bin/sh\necho \"$*\" >> '{calls}'\ncat <<'EOF'\n{installer}\nEOF\n", encoding="utf-8")
    curl.chmod(0o755)

    assert (launch("run", "--quiet", "--script", str(script), "stop", data=data).returncode, calls.exists()) == (0, False)
    assert (launch("install", "run", "--quiet", "--script", str(script), "stop").returncode, calls.exists()) == (0, False)

    result = launch("install", "run", "--quiet", "--script", str(script), "session-start", data=data)
    assert result.returncode == 3, result.stderr
    assert json.loads(result.stdout.decode("utf-8"))["arguments"] == ["session-start"]
    assert calls.read_text(encoding="utf-8").split() == ["-LsSf", "https://astral.sh/uv/0.13.10/install.sh"]
    assert (data / "logs" / "setup.log").read_text(encoding="utf-8") == "installed\n"
    assert (data / "setup" / "attempted").exists()
    assert not (data / "setup" / "lock").exists()

    shutil.rmtree(home / ".local")
    result = launch("install", "run", "--quiet", "--script", str(script), "session-start", data=data)
    assert (result.returncode, result.stdout) == (0, b"")
    assert len(calls.read_text(encoding="utf-8").splitlines()) == 1


@pytest.mark.skipif(sys.platform != "win32" or not shutil.which("uv"), reason="the launcher is PowerShell and needs uv")
def test_powershell_launcher_finds_uv_off_the_path_and_passes_stdin_and_the_exit_code_through(tmp_path):
    folder = tmp_path / "插件"
    folder.mkdir()
    launcher = folder / "uv.ps1"
    shutil.copy(ROOT / "hooks" / "uv.ps1", launcher)
    script = folder / "echo.py"
    script.write_text(SCRIPT, encoding="utf-8")
    home = tmp_path / "home"
    (home / ".local" / "bin").mkdir(parents=True)
    shutil.copy(shutil.which("uv"), home / ".local" / "bin" / "uv.exe")
    uv = str(Path(shutil.which("uv")).parent).rstrip("\\").lower()
    environment = {key: value for key, value in os.environ.items() if not key.upper().startswith(("UV_", "XDG_", "CLAUDE_PLUGIN_DATA"))}
    environment["PATH"] = os.pathsep.join(part for part in environment["PATH"].split(os.pathsep) if part and part.rstrip("\\").lower() != uv)
    environment.update(uv_folders(), USERPROFILE=str(home), HOME=str(home), LOCALAPPDATA=str(tmp_path / "local"))
    arguments = ["stop", "--portal", "", "--query", 'say "hi" there', "--path", "C:\\a b\\", "--quote", 'a\\"b', "--folder", "工作 目录"]

    def launch(*values: str) -> subprocess.CompletedProcess:
        command = ["powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", str(launcher), *values]
        return subprocess.run(command, check=False, input=json.dumps(PAYLOAD, ensure_ascii=False).encode("utf-8"), capture_output=True, env=environment, timeout=300)

    result = launch("run", "--quiet", "--script", str(script), *arguments)
    assert result.returncode == 3, result.stderr
    assert json.loads(result.stdout.decode("utf-8")) == {"payload": PAYLOAD, "arguments": arguments}

    shutil.rmtree(home / ".local")
    result = launch("run", "--quiet", "--script", str(script), "stop")
    assert (result.returncode, result.stdout) == (0, b"")
