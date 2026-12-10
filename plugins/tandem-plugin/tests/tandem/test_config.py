import importlib

from tandem import config, transcripts


def test_claude_config_dir_holds_the_data_and_the_transcripts(monkeypatch, tmp_path):
    monkeypatch.setenv("CLAUDE_CONFIG_DIR", str(tmp_path))
    monkeypatch.delenv("CLAUDE_PLUGIN_DATA", raising=False)
    try:
        assert importlib.reload(config).DATA == tmp_path / "plugins" / "data" / "tandem-plugin-mspbots"
        assert importlib.reload(transcripts).PROJECTS == tmp_path / "projects"
    finally:
        monkeypatch.undo()
        importlib.reload(config)
        importlib.reload(transcripts)


def test_addresses_are_trimmed_and_default_to_https():
    assert config.gateway(" agent.example.com/apps/tandem/ ") == "https://agent.example.com/apps/tandem"
    assert config.gateway("http://localhost:39300/") == "http://localhost:39300"
    assert config.gateway("") == ""


def test_the_token_is_kept_per_address(vault, monkeypatch):
    config.store("token-1")
    assert vault == {("tandem-plugin", config.GATEWAY): "token-1"}
    assert config.token() == "token-1"
    monkeypatch.setattr(config, "GATEWAY", "http://localhost:3300")
    config.token.cache_clear()
    assert config.token() == ""


def test_the_token_is_read_once_until_a_new_one_is_stored(vault, monkeypatch):
    import keyring

    reads = []
    monkeypatch.setattr(keyring, "get_password", lambda service, username: reads.append(username) or vault.get((service, username)))
    assert config.token() == config.token() == ""
    config.store("token-1")
    assert config.token() == config.token() == "token-1"
    assert reads == [config.GATEWAY, config.GATEWAY]


def test_an_unreadable_keyring_means_no_token(monkeypatch):
    import keyring

    def locked(service, username):
        raise RuntimeError("the credential store is locked")

    monkeypatch.setattr(keyring, "get_password", locked)
    assert config.token() == ""


def test_server_switches_win(data, monkeypatch):
    config.store("token-1")
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "true")
    settings = config.load()
    assert (settings.token, settings.upload, settings.limit, settings.images) == ("token-1", True, 0, True)

    config.remember({"content_upload": False, "max_chars": 5000, "capture_images": False})
    settings = config.load()
    assert (settings.upload, settings.limit, settings.images) == (False, 5000, False)


def test_local_switch_turns_content_off(data, monkeypatch):
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "false")
    assert config.load().upload is False


def test_zero_turns_truncation_off(data):
    config.remember({"max_chars": 0})
    assert config.load().limit == 0


def test_bad_server_values_fall_back(data, monkeypatch):
    monkeypatch.delenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", raising=False)
    config.remember({"max_chars": "lots"})
    assert config.load().limit == 0
    config.remember({"max_chars": -1})
    assert config.load().limit == 0
    config.CACHE.write_text("[]", encoding="utf-8")
    assert config.load().upload is True


def test_exclusions_come_from_the_server(data):
    assert config.load().exclusions == ()
    config.remember({"exclusions": [{"repository": "github.com/acme/*"}, {}, {"folder": 3}, "all"]})
    assert config.load().exclusions == ({"repository": "github.com/acme/*"}, {})
    config.remember({"exclusions": "all"})
    assert config.load().exclusions == ()


def test_cloud_sessions_use_the_organization_key(data, monkeypatch):
    config.store("token-1")
    monkeypatch.setattr(config, "CLOUD", True)
    assert config.load().token == config.PLACEHOLDER
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_TANDEM_KEY", " key-1 ")
    assert config.load().token == "key-1"
    monkeypatch.setattr(config, "CLOUD", False)
    assert config.load().token == "token-1"


def test_cloud_sessions_upload_content_only_when_tandem_turns_it_on(data, monkeypatch):
    monkeypatch.setattr(config, "CLOUD", True)
    assert config.load().upload is False
    config.remember({"content_upload": True})
    assert config.load().upload is True
    monkeypatch.setenv("CLAUDE_PLUGIN_OPTION_CONTENT_UPLOAD", "false")
    assert config.load().upload is False


def test_only_a_uuid_counts_as_the_claude_account(monkeypatch):
    for value, expected in (("D1E2C07D-8D96-45CB-A3E6-AC01A9A316D4 ", "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4"), ("not-a-uuid", ""), ("", "")):
        monkeypatch.setenv("CLAUDE_CODE_ACCOUNT_UUID", value)
        try:
            assert importlib.reload(config).ACCOUNT == expected
        finally:
            monkeypatch.undo()
            importlib.reload(config)
