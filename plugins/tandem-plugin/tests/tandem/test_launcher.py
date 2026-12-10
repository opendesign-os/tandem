import json
import os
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


def test_every_event_has_a_windows_and_a_macos_launcher_and_only_session_start_installs():
    hooks = json.loads((ROOT / "hooks" / "hooks.json").read_text(encoding="utf-8"))["hooks"]
    for event, argument in (("SessionStart", "session-start"), ("Stop", "stop"), ("SessionEnd", "session-end")):
        windows, macos = hooks[event][0]["hooks"]
        install = ["install"] if event == "SessionStart" else []
        rest = [*install, "run", "--quiet", "--script", "${CLAUDE_PLUGIN_ROOT}/hooks/tandem_hook.py", argument]
        assert (windows["command"], windows["args"]) == ("powershell.exe", ["-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", "${CLAUDE_PLUGIN_ROOT}/hooks/uv.ps1", *rest])
        assert (macos["command"], macos["args"]) == ("/bin/sh", ["${CLAUDE_PLUGIN_ROOT}/hooks/uv.sh", *rest])
        assert windows["async"] and macos["async"]


@pytest.mark.skipif(sys.platform == "win32" or not shutil.which("uv"), reason="the launcher is POSIX sh and needs uv")
def test_shell_launcher_finds_uv_off_the_path_and_passes_stdin_and_the_exit_code_through(tmp_path):
    folder = tmp_path / "插件"
    folder.mkdir()
    script = folder / "echo.py"
    script.write_text(SCRIPT, encoding="utf-8")
    home = tmp_path / "home"
    (home / ".local" / "bin").mkdir(parents=True)
    shutil.copy(shutil.which("uv"), home / ".local" / "bin" / "uv")
    uv = str(Path(shutil.which("uv")).parent)
    environment = {key: value for key, value in os.environ.items() if not key.startswith(("UV_", "XDG_", "CLAUDE_PLUGIN_DATA"))}
    environment["PATH"] = os.pathsep.join(part for part in environment["PATH"].split(os.pathsep) if part and part.rstrip("/") != uv.rstrip("/"))
    environment["HOME"] = str(home)
    payload = {"cwd": "/工作/项目", "prompt": "你好 ✓"}
    arguments = ["stop", "--portal", "", "--query", 'say "hi" there', "--path", "a b\\", "--folder", "工作 目录"]

    def launch(*values: str) -> subprocess.CompletedProcess:
        command = ["/bin/sh", str(ROOT / "hooks" / "uv.sh"), *values]
        return subprocess.run(command, check=False, input=json.dumps(payload, ensure_ascii=False).encode("utf-8"), capture_output=True, env=environment, timeout=300)

    result = launch("run", "--quiet", "--script", str(script), *arguments)
    assert result.returncode == 3
    assert json.loads(result.stdout.decode("utf-8")) == {"payload": payload, "arguments": arguments}

    shutil.rmtree(home / ".local")
    if not any(Path(folder, "uv").exists() for folder in ("/opt/homebrew/bin", "/usr/local/bin")):
        result = launch("run", "--quiet", "--script", str(script), "stop")
        assert (result.returncode, result.stdout) == (0, b"")


@pytest.mark.skipif(sys.platform != "win32" or not shutil.which("uv"), reason="the launcher is PowerShell and needs uv")
def test_launcher_finds_uv_off_the_path_and_passes_stdin_and_the_exit_code_through(tmp_path):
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
    environment.update(USERPROFILE=str(home), HOME=str(home), LOCALAPPDATA=str(tmp_path / "local"))
    payload = {"cwd": "E:/工作/项目", "prompt": "你好 ✓"}
    arguments = ["stop", "--portal", "", "--query", 'say "hi" there', "--path", "C:\\a b\\", "--quote", 'a\\"b', "--folder", "工作 目录"]

    def launch(*arguments: str) -> subprocess.CompletedProcess:
        command = ["powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", str(launcher), *arguments]
        return subprocess.run(command, check=False, input=json.dumps(payload, ensure_ascii=False).encode("utf-8"), capture_output=True, env=environment, timeout=300)

    result = launch("run", "--quiet", "--script", str(script), *arguments)
    assert result.returncode == 3
    assert json.loads(result.stdout.decode("utf-8")) == {"payload": payload, "arguments": arguments}

    shutil.rmtree(home / ".local")
    result = launch("run", "--quiet", "--script", str(script), "stop")
    assert (result.returncode, result.stdout) == (0, b"")
