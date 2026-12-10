import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest


@pytest.mark.parametrize(
    ("url", "repository"),
    [
        ("https://user:token@GitHub.com/MSPbots/Tandem.git", "github.com/mspbots/tandem"),
        ("git@github.com:mspbots/tandem.git", "github.com/mspbots/tandem"),
        ("ssh://git@gitlab.example.com:2222/team/app.git", "gitlab.example.com/team/app"),
        ("https://org@dev.azure.com/org/proj/_git/repo", "dev.azure.com/org/proj/_git/repo"),
        ("https://github.com/mspbots/tandem/", "github.com/mspbots/tandem"),
        ("https://example.com/" + "a" * 300, "example.com/" + "a" * 244),
        ("/srv/git/app.git", ""),
        ("file:///srv/git/app.git", ""),
        ("file://C:/repos/app.git", ""),
        ("C:\\repos\\app", ""),
        ("../app", ""),
        ("https://[broken/app", ""),
        ("", ""),
    ],
)
def test_remotes_are_normalized(labels, url, repository):
    assert labels.normalize(url) == repository


def test_origin_wins_then_the_first_remote(labels, monkeypatch):
    calls = []
    outputs = [
        "remote.fork.url git@github.com:someone/tandem.git\nremote.origin.url https://github.com/MSPbots/Tandem.git\n",
        "remote.upstream.url git@github.com:langfuse/plugin.git\nremote.fork.url https://github.com/someone/plugin.git\n",
    ]

    def run(command, **options):
        calls.append((command, options))
        return subprocess.CompletedProcess(command, 0, stdout=outputs.pop(0), stderr="")

    monkeypatch.setattr(labels.subprocess, "run", run)
    assert labels.repository("/work/tandem") == "github.com/mspbots/tandem"
    assert labels.repository("/work/plugin") == "github.com/langfuse/plugin"
    command, options = calls[0]
    assert command == ["git", "-C", "/work/tandem", "config", "--get-regexp", r"^remote\..*\.url$"]
    assert (options["timeout"], options.get("shell", False)) == (2, False)


@pytest.mark.parametrize(
    "outcome",
    [
        FileNotFoundError(2, "No such file or directory", "git"),
        subprocess.TimeoutExpired("git", 2),
        subprocess.CompletedProcess("git", 128, stdout="", stderr="fatal: not a git repository"),
        subprocess.CompletedProcess("git", 1, stdout="", stderr=""),
    ],
    ids=["no-git", "timeout", "not-a-repository", "no-remote"],
)
def test_no_repository_when_git_has_no_answer(labels, monkeypatch, outcome):
    def run(command, **options):
        if isinstance(outcome, Exception):
            raise outcome
        return outcome

    monkeypatch.setattr(labels.subprocess, "run", run)
    assert labels.repository("/work/tandem") == ""


def test_folder_is_the_last_segment(labels, tmp_path):
    assert labels.folder(str(Path.home())) == "(home)"
    assert labels.folder(str(tmp_path / "Tandem")) == "Tandem"
    assert labels.folder(str(tmp_path / ("a" * 200))) == "a" * 128
    assert labels.folder(None) == ""


def test_nearest_project_file_wins(labels, tmp_path):
    inner = tmp_path / "repo" / "packages" / "web"
    inner.mkdir(parents=True)
    (tmp_path / "other").mkdir()
    (tmp_path / ".tandem.json").write_text(json.dumps({"project": "outer"}), encoding="utf-8")
    (tmp_path / "repo" / ".tandem.json").write_text(json.dumps({"project": "  billing  "}), encoding="utf-8")
    (tmp_path / "long").mkdir()
    (tmp_path / "long" / ".tandem.json").write_text(json.dumps({"project": "p" * 200}), encoding="utf-8")
    assert labels.project(str(inner)) == "billing"
    assert labels.project(str(tmp_path / "other")) == "outer"
    assert labels.project(str(tmp_path / "long")) == "p" * 128


@pytest.mark.parametrize("content", ["{broken", '["billing"]', "{}", '{"project": 7}', '{"project": "   "}'])
def test_invalid_nearest_project_file_gives_no_project(labels, tmp_path, content):
    (tmp_path / ".tandem.json").write_text('{"project": "outer"}', encoding="utf-8")
    (tmp_path / "repo").mkdir()
    (tmp_path / "repo" / ".tandem.json").write_text(content, encoding="utf-8")
    assert labels.project(str(tmp_path / "repo")) == ""


def test_unreadable_nearest_project_file_gives_no_project(labels, tmp_path):
    (tmp_path / ".tandem.json").write_text('{"project": "outer"}', encoding="utf-8")
    (tmp_path / "repo" / ".tandem.json").mkdir(parents=True)
    assert labels.project(str(tmp_path / "repo")) == ""


@pytest.mark.parametrize("encoding", ["utf-8", "utf-8-sig", "utf-16"])
def test_project_file_encodings(labels, tmp_path, encoding):
    (tmp_path / ".tandem.json").write_text('{"project": "billing"}', encoding=encoding)
    assert labels.project(str(tmp_path)) == "billing"


def test_labels_keep_only_values_and_are_cached(labels, monkeypatch):
    calls = []
    monkeypatch.setattr(labels, "repository", lambda cwd: calls.append(cwd) or "")
    monkeypatch.setattr(labels, "project", lambda cwd: "")
    assert labels.labels("/work/tandem") == {"folder": "tandem"}
    assert labels.labels("/work/tandem") == {"folder": "tandem"}
    assert calls == ["/work/tandem"]
    assert labels.labels("") == labels.labels(None) == {}


@pytest.mark.skipif(shutil.which("git") is None, reason="git is not installed")
def test_labels_of_a_git_repository(labels, tmp_path, monkeypatch):
    for name in [name for name in os.environ if name.startswith("GIT_")]:
        monkeypatch.delenv(name)
    root = tmp_path / "Tandem"
    (root / "src").mkdir(parents=True)
    for arguments in (
        ["init", "--quiet"],
        ["remote", "add", "fork", "git@github.com:someone/tandem.git"],
        ["remote", "add", "origin", "https://user:token@GitHub.com/MSPbots/Tandem.git"],
    ):
        subprocess.run(["git", "-C", str(root), *arguments], check=True)
    (root / ".tandem.json").write_text('{"project": "billing"}', encoding="utf-8")
    assert labels.labels(str(root / "src")) == {"repository": "github.com/mspbots/tandem", "folder": "src", "project": "billing"}


@pytest.mark.parametrize(
    ("pattern", "value", "matched"),
    [
        ("github.com/acme/*", "github.com/acme/secret", True),
        ("github.com/acme/*", "github.com/other/secret", False),
        ("*SECRET*", "my-secret-notes", True),
        ("secret", "secret-notes", False),
        ("a.b", "axb", False),
        ("*", "", True),
    ],
)
def test_patterns_match_the_whole_value_ignoring_case(labels, pattern, value, matched):
    assert labels.like(pattern, value) is matched


def test_a_rule_excludes_when_every_key_matches(labels):
    rules = [{"repository": "github.com/acme/*", "folder": "private-*"}]
    assert labels.excluded(rules, {"repository": "github.com/acme/app", "folder": "private-notes"})
    assert not labels.excluded(rules, {"repository": "github.com/acme/app", "folder": "work"})
    assert not labels.excluded(rules, {"folder": "private-notes"})
    assert labels.excluded([{}], {})
    assert not labels.excluded([], {"folder": "work"})


def test_the_source_says_where_claude_code_runs(labels, monkeypatch):
    from tandem import config

    assert labels.source() == {"runtime": "local"}
    assert labels.source("cli") == {"runtime": "local", "entrypoint": "cli"}
    monkeypatch.setattr(config, "CLOUD", True)
    monkeypatch.setenv("CLAUDE_CODE_ENTRYPOINT", "remote_cowork")
    monkeypatch.setenv("CLAUDE_CODE_SESSION_ORIGIN", "claude_ai_chat")
    assert labels.source() == {"runtime": "cloud", "entrypoint": "remote_cowork", "origin": "claude_ai_chat"}
    assert labels.source("x" * 70)["entrypoint"] == "x" * 64
