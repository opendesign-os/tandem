# tandem-plugin

A Claude Code plugin that reports usage stats and conversation traces to Tandem and adds three local commands. It is a fork of the [Langfuse Claude Code observability plugin](https://github.com/langfuse/Claude-Observability-Plugin) v1.2.2 (MIT).

The organization installs it on every employee's computer through Claude Code managed settings, from the marketplace at the root of this repository: see [Rolling out to the organization](#rolling-out-to-the-organization). The plugin installs uv by itself when the computer doesn't have it. When a session starts without a valid token, the plugin opens the Tandem sign-in page in the browser; the employee signs in once on each computer and reporting starts: see [First use](#first-use).

## Rolling out to the organization

The steps follow the Claude Code and claude.com documentation as checked on 2026-12-04, see [Sources](#sources).

Before you start:

| Where | What |
|---|---|
| Tandem | Deployed and healthy at `https://tandem.mspbots.ai`, see [DEPLOY.md](../../DEPLOY.md) |
| Platform | `https://agent.mspbots.ai/apps/tandem` is published and serves `/authorize` and `/device`. Tandem has no OIDC sign-in, so employees can link the plugin only there |
| claude.ai | A Team or Enterprise organization, and its Owner or Primary Owner for step 1 |
| Computers: Claude Code | v2.1.285 or later, signed in with the company claude.ai account: API keys and third-party providers don't receive server-managed settings. The terminal, the VS Code and JetBrains extensions and the Code tab of Claude Desktop run the plugin; Claude Code in the cloud, Cowork and chat take their plugins from the claude.ai organization instead, see [In claude.ai](#in-claudeai) |
| Computers: system | Windows 10/11 or macOS. The macOS launcher `uv.sh` and the skills' rule for it come from `jeffery-gao-20260121/tandem-mac`, a macOS-only build whose full test suite passes on a Mac and which keeps the token in the login keychain (2026-12-09). Not yet tested: whether, on a Mac, the Windows hook of each event fails without a message as it does the other way round |
| Computers: tools | git on PATH, for Claude Code to clone the marketplace; on a Mac, the Xcode Command Line Tools (`xcode-select --install`) or Homebrew's git. uv is optional: the plugin looks for it on PATH and in its usual install folders, and when it finds none, the first session start installs uv 0.13.10 with its official installer into `%USERPROFILE%\.local\bin` on Windows or `~/.local/bin` on macOS and adds that folder to the user PATH |
| Computers: network | `github.com`, `api.anthropic.com`, `tandem.mspbots.ai`; `astral.sh` for the installer script and `releases.astral.sh`, or the GitHub release of uv, for uv itself when the plugin installs uv (`UV_INSTALLER_GITHUB_BASE_URL` points the second download at an IT mirror; the installer script still comes from `astral.sh`); PyPI or the uv mirrors IT sets, from which uv fetches Python 3.12 and the hook's dependencies on first use |

### 1. Add the managed settings

In claude.ai, open **Organization settings** → **Claude Code** → **Managed settings** (`https://claude.ai/admin-settings/claude-code`), add these keys to the JSON next to any keys already there, and save:

```json
{
  "extraKnownMarketplaces": {
    "mspbots": {
      "source": {
        "source": "github",
        "repo": "opendesign-os/tandem",
        "sparsePaths": [".claude-plugin", "plugins"]
      },
      "autoUpdate": true
    }
  },
  "enabledPlugins": {
    "tandem-plugin@mspbots": true
  },
  "pluginConfigs": {
    "tandem-plugin@mspbots": {
      "options": {
        "TANDEM_LOGIN_URL": "https://agent.mspbots.ai/apps/tandem"
      }
    }
  }
}
```

| Entry | Value | Where the value comes from |
|---|---|---|
| Key under `extraKnownMarketplaces` | `mspbots` | `name` in `.claude-plugin/marketplace.json` at the root of this repository; the two must match |
| `repo` | `opendesign-os/tandem` | This repository. It is public, so computers clone it without credentials |
| `sparsePaths` | `.claude-plugin`, `plugins` | The two folders the marketplace uses; computers check out only these |
| `autoUpdate` | `true` | Computers update the plugin in the background, see [Releasing](#releasing) |
| Key under `enabledPlugins` and `pluginConfigs` | `tandem-plugin@mspbots` | `name` of the plugin's entry in `marketplace.json`, `@`, the marketplace name. `true` installs the plugin and keeps it on; employees can't turn it off |
| `TANDEM_LOGIN_URL` | `https://agent.mspbots.ai/apps/tandem` | The platform address above: the sign-in page the plugin opens by itself when a session starts without a valid token. `/tandem-login <address>` signs in on another site for one sign-in. `TANDEM_URL` is left out: its default is `https://tandem.mspbots.ai` |

- Claude Code fetches server-managed settings at startup and every hour, then registers the marketplace and installs the plugin at the start of the employee's next session.
- By default Claude Code applies one managed source per computer, server-managed settings first, so keep these keys in the same JSON as the organization's other Claude Code policy. On Enterprise with group configurations, put them in every group's configuration and in **Everyone else**: configurations don't merge.
- 【需实测】 The settings reference lets managed settings set `pluginConfigs`, keyed by plugin ID, but doesn't say whether the hooks then receive it as `CLAUDE_PLUGIN_OPTION_TANDEM_LOGIN_URL` and `/tandem-login` as `${user_config.TANDEM_LOGIN_URL}`. Step 2 tests it: if the sign-in page that opens reads `Members do not sign in on this site`, they don't; remove `pluginConfigs` and have employees set the sign-in address themselves, see [Troubleshooting](#troubleshooting).

Computers get the plugin through managed settings, not through **Organization settings** → **Plugins & skills**: organization sync there takes only private or internal repositories on github.com, and a plugin it syncs loads as `tandem-plugin@synced`, while the scripts of the skills, which don't receive `CLAUDE_PLUGIN_DATA`, expect the data folder of `tandem-plugin@mspbots`, `tandem-plugin-mspbots`. Organization sync is the only way into claude.ai, though, so the company's private copy of the plugin goes out there too, see [In claude.ai](#in-claudeai); the scripts of its skills there keep their own files in the fallback folder, apart from the hooks'.

### 2. Check on one computer

| Where | What you should see |
|---|---|
| Claude Code, started again: `/status` | **Setting sources** lists `Enterprise managed settings (remote)`. If not, the `Managed settings (remote)` line of `claude doctor` tells why the fetch failed or was skipped |
| Claude Code: `/plugin` → **Installed** | `tandem-plugin` at **Managed** scope. The first session clones the marketplace in the background; if the plugin isn't listed yet, run `/reload-plugins` or start Claude Code again |
| Shell: `claude plugin configure tandem-plugin@mspbots` | `TANDEM_LOGIN_URL` marked `set` |
| The same computer | [First use](#first-use) through to **Reporting** on **My plugin** |

### 3. Tell the employees

Tell every employee that a browser tab will ask them to sign in to Tandem when Claude Code starts, as in [First use](#first-use). Until they sign in, the plugin sends nothing; if they close the tab, it asks again a day later, or they run `/tandem-login`.

### MDM or a file instead

Computers that don't receive server-managed settings take the same JSON through MDM or a file. A computer that receives any server-managed key ignores the plugin keys from these sources.

| System | Where |
|---|---|
| Windows | `C:\Program Files\ClaudeCode\managed-settings.json`, written with administrator rights; or, through Intune or Group Policy, the JSON as the `REG_SZ` value `Settings` under `HKLM\SOFTWARE\Policies\ClaudeCode` |
| macOS | `/Library/Application Support/ClaudeCode/managed-settings.json`, or a configuration profile for the domain `com.anthropic.claudecode` |
| Linux and WSL | `/etc/claude-code/managed-settings.json` |

`/status` then lists `Enterprise managed settings (file)` or `(HKLM)`.

### Installing by hand

On a computer outside the managed settings, such as one for testing a change, install at user scope from a shell:

```
claude plugin marketplace add opendesign-os/tandem --sparse .claude-plugin plugins
claude plugin install tandem-plugin@mspbots --config TANDEM_LOGIN_URL=https://agent.mspbots.ai/apps/tandem
```

In a Claude Code session the same takes `/plugin marketplace add opendesign-os/tandem`, then `/plugin install tandem-plugin@mspbots` with **Install for you (user scope)**, then `/plugin configure tandem-plugin@mspbots` to fill in **Sign-in address**. Auto-update is off for a marketplace added by hand: turn it on in `/plugin` → **Marketplaces**, or update with the commands under [Releasing](#releasing).

### Permissions on employees' computers

| What runs | Prompts | Why |
|---|---|---|
| The hooks: SessionStart, Stop and SessionEnd, all in the background | None | Each event has two hooks that start a launcher directly, without a shell, as the employee, outside permission rules and the sandbox: `powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "${CLAUDE_PLUGIN_ROOT}/hooks/uv.ps1" … run --quiet --script "${CLAUDE_PLUGIN_ROOT}/hooks/tandem_hook.py" …` for Windows and `/bin/sh "${CLAUDE_PLUGIN_ROOT}/hooks/uv.sh" …` for macOS. On each computer the other one can't start and fails without a message. The launcher finds uv and runs it; only SessionStart may install it, at most once an hour, and writes the installer's output to `logs/setup.log` in the plugin's data folder. Not yet tested: whether a group policy that enforces AllSigned stops the hooks despite `-ExecutionPolicy Bypass`. The processes they start in the background, for the conversation upload, the end of a session and the sign-in, have no console window |
| The sign-in that the SessionStart hook starts without a valid token | None | It opens the default browser and listens on `127.0.0.1` for 10 minutes at most |
| The token in Windows Credential Manager or the macOS login keychain | None | An item `tandem-plugin` of the employee's account, read by the hooks and written by the sign-in. Not yet tested: whether macOS asks for keychain access again after uv updates its Python |
| The launcher in `/tandem-login`, `/tandem-weekly` and `/tandem-find` | None | Each skill's `allowed-tools` pre-approves `Bash(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *)`, `PowerShell(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *)` and `Bash(/bin/sh *uv.sh* run --quiet --script *)` for its turn, which run the launcher the way the hooks do, without installing. The wildcards are needed because the path to the launcher is quoted and differs per computer; a command that puts the path in a shell variable is not covered, and Claude Code refuses it as unverifiable (2026-12-09, Claude Code 2.1.339, on a Mac); on Windows Claude Code runs them with the PowerShell tool, which is on by default for claude.ai accounts. The pre-approval holds even when the organization sets `allowManagedPermissionRulesOnly`, because the marketplace is declared in the managed `extraKnownMarketplaces` (v2.1.284 or later) |
| Anything else Claude runs | As usual | The employee's permission settings |

## First use

Each employee, once on each computer:

1. Start Claude Code signed in with the company claude.ai account. The plugin opens `https://agent.mspbots.ai/apps/tandem/authorize` in the default browser. If no page opens, for example because the plugin arrived during this session, start Claude Code again or run the command that **My plugin** shows in its linking steps, `/tandem-login https://agent.mspbots.ai/apps/tandem`.
2. Sign in there if the page asks. The tab then reads **Tandem is connected** with your email; close it and go back to Claude Code. When the sign-in fails, the tab reads **Signing in to Tandem failed** with the reason and, when Tandem answered, a request ID to give the administrator.
3. Keep working. Your usage is reported from the end of the current turn, without a restart; the sessions of the last 30 days on this computer follow in the background from the next session start.
4. Open `https://agent.mspbots.ai/apps/tandem`, which takes you into Tandem, then **Workspace** → **My plugin**. The card reads **Reporting**, with the time of the last report and the plugin version. **Not reported yet** means the token is issued and no turn has arrived; **Not linked** means your account has no valid token.

If you close the page without signing in, the plugin asks again a day later; to sign in before that, run `/tandem-login`. Without a browser on the computer, such as over SSH, `/tandem-login` switches to a code by itself; to ask for one, run `/tandem-login --code`, open the link it shows on any device, check the 8-letter code and approve it within 10 minutes.

## In claude.ai

Claude Code sessions in the cloud (claude.ai/code), Cowork and chat run on Linux machines of Anthropic and take their plugins from the claude.ai organization, not from managed settings. The organization adds this plugin from its private plugin repository under **Plugins & skills** of the claude.ai organization settings, and claude.ai syncs it into its members' sessions as `tandem-plugin@synced`. 【需实测】 Whether a computer that has both the managed copy and the synced copy runs the hooks once: the `logs/tandem.log` of the two data folders, `tandem-plugin-mspbots` and `tandem-plugin-synced`, tells.

The plugin knows it runs there from `CLAUDE_CODE_REMOTE=true`, and then:

- It never opens a sign-in page and has no credential store to read a token from.
- It reports with `TANDEM_KEY`: an organization API key with the role `cloud`, which carries only `tandem.events.write`. A Tandem administrator creates it under **Admin** → **API keys** and sets it as the default of the option in the private plugin repository, because claude.ai asks no one for plugin options. With the key, Tandem takes usage stats, always as `runtime` `cloud`, and conversations, when content upload is on for that member, from the member who linked the claude.ai account in `CLAUDE_CODE_ACCOUNT_UUID`; for an account nobody linked it answers `403 unbound_account` and the events wait in the session. The conversation upload sends the account as the Basic user name with the key as the password, and Tandem marks those conversations in Langfuse with `member.credential` `key` and `member.account_uuid`. Every employee can read the key, so it can do nothing but report: whoever also knows a colleague's account UUID can report stats and conversations in the colleague's name, which the mark lets reviewers tell apart. Leave its validity empty so that it doesn't expire: an expired key would stop the reports from claude.ai for everyone at once, and a new one takes a plugin release. Replace it when someone who knew it leaves or it leaks: create the next one, release the plugin with it, then revoke the old one.
- Claude Code cloud sessions report the same way. The organization's outbound allowlist doesn't cover them (2026-12-10): in each cloud environment, open its settings to **Edit cloud environment**, set **Network access** to **Limited** and add `tandem.mspbots.ai` under **Allowed domains**, keeping **Allow package managers** checked. An Owner can instead share one environment set up this way and make it the organization default, at claude.ai/admin-settings. Don't add a network secret for that host: the proxy of the session replaces the authorization of every request to it with the secret, so the key never arrives (2026-12-10). Cowork and chat ignore these secrets.
- Each Stop there sends the turn it ended at once, as at the end of a session: the machine may go away without a SessionEnd, and no later session start catches up, so the last turn of every session, and all of a one-question session, would otherwise never go out. What a background task adds after the Stop is no longer counted.
- It doesn't send sessions from before the plugin and the link, which these machines don't keep; a session reopened later goes out in full, earlier turns included.

Every request carries the claude.ai account in `X-Claude-Account-UUID` when Claude Code gives one; with a personal token, Tandem records the account on that token, which links it to the member. The Code tab of Claude Desktop gives it, so signing in there links the account at once; 【需实测】 whether the terminal gives it. An employee who uses only claude.ai runs `/tandem-login` in a chat once: it signs in with a code, links the account with the token it receives, and keeps no token. The first member to link an account keeps it: Tandem refuses another member's token and records `tandem.tokens.conflict` in the audit. Revoking the token unlinks the account, under **Admin** → **Tokens**, on **My plugin**, or when the member's data is deleted or the member leaves.

Known gaps, as of 2026-12-10:

- The variables the plugin reads there, the claude.ai account, the entrypoint and the origin, are not documented. Cowork also runs in a mode where hooks may not run and the transcript is missing ([anthropics/claude-code#107077](https://github.com/anthropics/claude-code/issues/107077), [#113840](https://github.com/anthropics/claude-code/issues/113840)); those sessions are not reported.
- Cowork hands the hooks a copy of the transcript without the effort level, the working directory or the entrypoint, so its turns have no repository or folder label. The plugin takes the effort level from the input of the Stop hook, `effort.level` and `model`, for the turn still open when the Stop fires, and keeps it until that turn goes out; 【需实测】 that this is the turn the Stop ended in a Cowork session of several turns.
- 【需实测】 Turn numbers when a Cowork session resumes on another machine: the plugin numbers the turns of the transcript it is given, and a transcript that starts later would repeat numbers, whose turns Tandem would then drop as duplicates.
- 【需实测】 Tool names in Cowork, which may differ from the built-in ones and then count as `other`.
- 【需实测】 Whether the background upload of a conversation finishes before Cowork recycles the machine; what doesn't is not picked up again. And whether the cloud machines can reach the storage that Langfuse hands out for images.

## Signing in

The plugin gets a personal token from Tandem, which is its OAuth 2.0 authorization server; the client is `tandem-plugin`. `scripts/login.py` does all of it:

- **Automatically**: when a session starts without a token, or Tandem refuses the token, the SessionStart hook runs `login.py start --automatic` in the background, which starts the browser sign-in below. It doesn't when a sign-in started in the last 24 hours and didn't succeed, or when the computer has no browser to show.
- **Browser** (also the default of `/tandem-login`): the authorization code flow with PKCE (RFC 7636) and a loopback redirect (RFC 8252). `start` hands a state and a code verifier to a background process that listens on `http://127.0.0.1:<free port>/callback` and outlives the script, then opens `<sign-in address>/authorize` in the browser and prints the address in case no window appears. The employee signs in there and the page sends the browser back to the listener with a code, without anything to approve; the listener exchanges the code and the verifier at `/v1/token`, stores the token and shows the result in the tab. It stops after the callback, after 10 minutes, or as soon as another sign-in starts.
- **User code**: the device authorization of RFC 8628, from `/tandem-login` only. `start --code` asks Tandem for a code and shows `<sign-in address>/device?user_code=…`; the employee checks the code on that page and approves it, and `wait` polls until then. `start` falls back to it by itself in SSH sessions, on Linux without `DISPLAY` or `WAYLAND_DISPLAY`, without a browser, or when the listener does not start within 5 seconds.

`/tandem-login` runs `scripts/login.py start` and then `scripts/login.py wait`; each `wait` returns after about 90 seconds and Claude runs it again while it reports `pending`. `/tandem-login <address>` signs in on the site at that address for this sign-in, in place of the sign-in address below; the linking steps on **My plugin** of Tandem and of the platform show the command with their own address, worked out from the address of the page, such as `/tandem-login https://agent.mspbots.ai/apps/tandem`. The token still comes from `TANDEM_URL`, so a site given this way can't send the reports elsewhere.

The token goes into Windows Credential Manager or the macOS login keychain through keyring, as `tandem-plugin` whose user name is the Tandem address; it is never written into the plugin options or a file. The hooks read it every time they run, so a new token is used at once. The sign-in in progress, and the last one started automatically, are kept in `login.json` in the plugin data folder.

`TANDEM_KEY` is the organization key for claude.ai, see [In claude.ai](#in-claudeai); computers don't use it. Two options set the addresses:

- `TANDEM_URL`: the address of Tandem, `https://tandem.mspbots.ai` unless set; the hooks, the content upload and the token requests of `login.py` use it. To test against a local Tandem, install with `--config TANDEM_URL=http://localhost:39300`.
- `TANDEM_LOGIN_URL`: the sign-in address whose `/authorize` and `/device` pages the plugin opens, unless `/tandem-login` is given one; `TANDEM_URL` when empty, so the pages of Tandem itself. An application that signs employees in on its own sets it to its address, for example `https://agent.mspbots.ai/apps/tandem`, and serves both pages with the user keys its system key issues. When Tandem has no OIDC sign-in configured, its own pages only tell the employee that member sign-in is closed, so the plugin must be installed with `TANDEM_LOGIN_URL` set to such an application, as in [Rolling out to the organization](#rolling-out-to-the-organization).

An address without a scheme, in an option or after `/tandem-login`, gets `https://`.

The hooks, the events, the modules in `hooks/tandem` and the commands are described in [docs/layers/端侧层.md](../../docs/layers/端侧层.md), the files the plugin keeps on the computer in [docs/layers/数据层.md](../../docs/layers/数据层.md#员工电脑上的数据).

## What is sent

- **Usage stats**: an event per turn (times, prompt length, tokens per model, tool calls, subagents, interruptions, the effort level Claude Code recorded and the model of the reply that recorded it) and an event when a session starts and when it ends.
- **Labels** on every usage stats event, only those that have a value:
  - `repository`: the git remote of the working directory (`origin`, otherwise the first remote) as `host/path`, without the scheme, credentials, port and `.git`, for example `github.com/mspbots/tandem`. Remotes without a host, such as local paths, give none.
  - `folder`: the last segment of the working directory, `(home)` for the home directory.
  - `project`: the Tandem project from `.tandem.json`, see [Pinning a repository to a project](#pinning-a-repository-to-a-project).
  - `runtime`: `local` on a computer, `cloud` in claude.ai.
  - `entrypoint`: where Claude Code was started, as the transcript or `CLAUDE_CODE_ENTRYPOINT` gives it, such as `cli`, `claude-desktop`, `claude-vscode`, `remote` for Claude Code in the cloud and `remote_cowork` for Cowork and chat.
  - `origin`: `CLAUDE_CODE_SESSION_ORIGIN`, such as `claude_ai_chat` for a session started from chat.
- **The claude.ai account**: its UUID in the header `X-Claude-Account-UUID` of every request, when Claude Code gives one.
- **Conversations**: the prompts, answers, thinking, tool inputs and results and images of each turn, unless "Upload conversations" is off in the plugin options or Tandem turns uploads off. Fields are uploaded in full unless the organization sets a length in Tandem (`max_chars`), and then each field is cut at that length. Secrets are redacted on the computer before upload: the rules of gitleaks v8.30.1 (`hooks/tandem/gitleaks/gitleaks.toml`, MIT, unchanged) and three of our own in `hooks/tandem/redaction.toml` (passwords in URLs, password assignments, `Authorization` headers) find them, and each one becomes `[REDACTED:<rule>]`. A field that can't be checked within 10 seconds per rule is replaced as a whole. Secrets in formats the rules don't know are uploaded as they are.
- **Earlier sessions**: the first time a token is used on a computer, the sessions of the last 30 days in the `projects` folder of the Claude Code configuration (`CLAUDE_CONFIG_DIR`, otherwise `~/.claude`) are sent as well, as usage stats and, when uploads are on, conversations. They go out in the background over the next session starts, at most 500 events each time; conversations go out about 2 MiB of transcript at a time, taking turns between sessions, and resume where they stopped. Images go up eight at a time. A piece that takes longer than 15 minutes, such as one with hundreds of screenshots, waits until the other sessions are sent and is tried again the next time.
- **Exclusions**: Tandem's system administrator can exclude repositories, folders, projects or members from reporting, under **System** → **Upload exclusions**. At each session start the plugin fetches the exclusions that apply to the signed-in member with the other settings and drops the matching usage stats events on the computer; once an event of a session matches, the conversation of that session is not uploaded either. Tandem drops matching data on arrival too, so an exclusion added in the middle of a session holds before the plugin fetches it. **My plugin** lists the exclusions that apply to the employee.

## Pinning a repository to a project

To count a repository's sessions toward a Tandem project, commit a `.tandem.json` at the root of the repository:

```json
{"project": "<project slug>"}
```

The plugin uses the nearest `.tandem.json` from the working directory up, so the project applies in every subfolder, and a `.tandem.json` in a subfolder overrides it there. If the nearest file cannot be read or has no valid `project`, sessions there carry no project.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| No `tandem-plugin` in `/plugin`, no `/tandem-login` | The managed settings didn't arrive: `/status` doesn't list `Enterprise managed settings (remote)` | Sign in with the company claude.ai account (`claude auth login`), not an API key or a third-party provider; `claude doctor` tells why the fetch failed or was skipped |
| `/plugin` → **Errors**: `Command 'git' not found or is in an unsafe location` | git isn't on PATH | Install Git for Windows, open a new terminal, check `git --version`, start Claude Code again |
| `/plugin` → **Errors**: `Git clone timed out after 120s` | `github.com` is slow or blocked | Open access to `github.com`, start Claude Code again |
| No usage reported after signing in, `logs/tandem.log` in the plugin's data folder stays empty | The hooks can't find or install uv: no network to `astral.sh`, or a group policy blocks PowerShell scripts | Read `logs/setup.log` in the plugin's data folder; install uv with `winget install --id=astral-sh.uv -e` on Windows or `curl -LsSf https://astral.sh/uv/install.sh \| sh` on macOS, then start Claude Code again |
| No sign-in page when Claude Code starts | A sign-in started less than a day ago and didn't finish, the plugin arrived during the session, or the computer has no browser | Run `/tandem-login https://agent.mspbots.ai/apps/tandem` |
| The sign-in tab reads `Cannot reach Tandem at <address>: <reason>` | This computer can't reach Tandem at that address; the reason names the certificate, name resolution, timeout or proxy problem | Open `<address>/healthz` in a browser on the same computer and send IT the reason and whether the page opened. Then run `/tandem-login` |
| The sign-in page reads `Members do not sign in on this site` | `TANDEM_LOGIN_URL` is empty, so the plugin opened Tandem's own page | Run `/tandem-login https://agent.mspbots.ai/apps/tandem`. For the sign-ins the plugin starts by itself, set **Sign-in address** to the same address in `/plugin configure tandem-plugin@mspbots` |
| `The sign-in expired after 10 minutes. Run /tandem-login again.` | The page wasn't finished in time | Run `/tandem-login` again |
| No browser window from `/tandem-login` | No browser on the computer | Open the address Claude shows, or run `/tandem-login --code` |
| **My plugin** stays at **Not reported yet** | No turn has ended since signing in, or the hooks fail | Use Claude Code for one turn. For details, turn on **Debug logging** in `/plugin configure tandem-plugin@mspbots` and read `%USERPROFILE%\.claude\plugins\data\tandem-plugin-mspbots\logs\tandem.log` |
| **Upgrade** on **My plugin** | The plugin is older than the minimum version shown next to it | `claude plugin marketplace update mspbots`, then `claude plugin update tandem-plugin@mspbots`, then start Claude Code again and use one turn |
| Nothing from Cowork or chat reaches Tandem | The claude.ai account isn't linked (`403 unbound_account` in `logs/tandem.log` of `tandem-plugin-synced`), `TANDEM_KEY` is empty or expired (`401`), or the session ran in a mode without hooks | Run `/tandem-login` once in a chat and approve the code; an administrator checks the key under **Admin** → **API keys** |

To stop the plugin:

- **For everyone**: in the managed settings, set `"tandem-plugin@mspbots": false` under `enabledPlugins`, which blocks the plugin at every scope, including copies installed by hand, and revoke the tokens in Tandem under **Admin** → **Tokens**. For claude.ai, remove the plugin under **Plugins & skills** and revoke the organization key under **Admin** → **API keys**. 【需实测】 Whether Claude Code then deletes the plugin's files and data folder from each computer. The token stays in Windows Credential Manager either way.
- **For one employee**: employees can't turn off or uninstall a plugin that managed settings install. Revoke their tokens under **Admin** → **Tokens**; their computers stop reporting at once, the plugin asks them to sign in again at the next session start, and their claude.ai accounts are unlinked. An employee who wants to send usage stats only turns off **Upload conversations** in `/plugin configure tandem-plugin@mspbots`; in claude.ai nobody can change the plugin's options, so there only `content_upload` in Tandem or an exclusion keeps conversations out. To keep one employee's data out of Tandem without asking them to sign in again, the system administrator adds an exclusion with only their email.
- **A copy installed by hand**: `claude plugin uninstall tandem-plugin@mspbots --scope user`; when no other scope has the plugin, this also deletes its options and data folder. The token stays in the system's credential store: on Windows remove the generic credential `tandem-plugin` under **Control Panel** → **Credential Manager** → **Windows Credentials**; on a Mac run `security delete-generic-password -s tandem-plugin`, or delete `tandem-plugin` in **Keychain Access**.

## Tests

```
uv run --group dev pytest tests/tandem
uv run --group dev pytest
```

The first command runs the wrapper tests, the second adds the upstream tests. The wrapper tests swap the system keyring for an in-memory one; on Windows, one of them starts a real background process to check that it has no console window. The launcher tests run `uv.ps1` on Windows and `uv.sh` elsewhere. The upstream tests assume POSIX: on Windows, seven of them fail because of `HOME`, `fcntl` locks and the log encoding. Run the full suite on Linux.

## Merging upstream

1. Copy `hooks/langfuse_hook.py`, `tests/conftest.py`, `tests/unit`, `tests/integration` and `tests/fixtures` from the new upstream release.
2. Run the full test suite. The wrapper calls upstream functions by name, so the tests in `tests/tandem` fail if one of them changes.
3. Update the upstream version at the top of this file, of `docs/layers/端侧层.md` and in the sources of the root `README.md`.

## Updating the redaction rules

1. Replace `hooks/tandem/gitleaks/gitleaks.toml` with `config/gitleaks.toml` of the new gitleaks release, unchanged, from `https://raw.githubusercontent.com/gitleaks/gitleaks/<tag>/config/gitleaks.toml`, and its `LICENSE` if that changed.
2. Run the tests in `tests/tandem`. They compile every rule and check that secrets are caught and ordinary text stays.
3. Update the gitleaks version in this file, in `docs/layers/端侧层.md` and in the root `README.md`.

## Releasing

Release the plugin together with Tandem, in one merge into `main`:

1. Raise `version` in `.claude-plugin/plugin.json`, for example from `0.3.0` to `0.4.0`. Claude Code compares this field to find an update, so without a new version employees keep the old copy whatever you push.
2. When the release changes what the plugin and Tandem expect from each other, such as how the plugin signs in or reports, set the default of `min_plugin_version` in `apps/api/internal/domain/tandem.go` to the new version in the same commit. Older plugins keep working; Tandem asks their employees to upgrade.
3. Merge into `main`. Dokploy deploys Tandem when the merge changes it, see [DEPLOY.md](../../DEPLOY.md#更新), and the marketplace offers the new plugin at once. Tag the commit from the repository root with `claude plugin tag plugins/tandem-plugin --push`, which checks the version and pushes the tag `tandem-plugin--v<version>`.
4. Employees' Claude Code refreshes the marketplace in the background, at a random moment within 10 minutes after the first message of a session, and shows `Plugin updated: tandem-plugin · Run /reload-plugins to apply`; the new version runs after `/reload-plugins` or at the next start. To update at once: `claude plugin marketplace update mspbots`, then `claude plugin update tandem-plugin@mspbots`, then start Claude Code again.
5. Follow the update in Tandem under **Admin** → **Tokens**, which counts valid tokens by the plugin version they last reported and those below the minimum version; employees below it see **Upgrade** on **My plugin**. To ask one unit for the new version before the default changes, set **Minimum plugin version** on that unit under **Admin** → **Settings**.

## Sources

Checked on 2026-12-04:

- Claude Code: [Manage plugins for your organization](https://code.claude.com/docs/en/plugins/org) · [Server-managed settings](https://code.claude.com/docs/en/server-managed-settings) · [Managed settings](https://code.claude.com/docs/en/managed-settings) · [`pluginConfigs`](https://code.claude.com/docs/en/settings-reference#pluginconfigs) · [Plugin loading](https://code.claude.com/docs/en/plugins/loading) · [Plugin commands](https://code.claude.com/docs/en/plugins/cli-reference) · [Install and manage plugins](https://code.claude.com/docs/en/plugins/install) · [Marketplace reference](https://code.claude.com/docs/en/plugins/marketplace-reference) · [Plugin security](https://code.claude.com/docs/en/plugins/security) · [Troubleshoot plugins](https://code.claude.com/docs/en/plugins/troubleshooting) · [Hooks](https://code.claude.com/docs/en/hooks) · [Skills](https://code.claude.com/docs/en/skills) · [PowerShell tool](https://code.claude.com/docs/en/tools-reference#powershell-tool)
- claude.com: [Sync your organization's plugins from a repository](https://claude.com/docs/plugins/org-sync) · [Roll out a plugin to your whole organization](https://claude.com/docs/plugins/org-rollout)
- uv: [Installation](https://docs.astral.sh/uv/getting-started/installation/)

Checked on 2026-12-06:

- gitleaks: [rules of v8.30.1](https://github.com/gitleaks/gitleaks/blob/v8.30.1/config/gitleaks.toml), the latest release
- regex: [timeouts and version 1 behaviour](https://pypi.org/project/regex/)
