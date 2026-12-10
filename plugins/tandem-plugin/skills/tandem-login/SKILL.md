---
name: tandem-login
description: Sign in to Tandem: a browser opens the sign-in page and the plugin is connected once the user signs in; with a user code instead when the user asks for it or this computer has no browser. In claude.ai (cloud sessions, Cowork and chat) it links the claude.ai account to the member with a user code. The plugin opens the sign-in page by itself when a session on a computer starts without a valid token; use this when that page was closed or never appeared, when Tandem reports an invalid token or an unlinked claude.ai account, when the user gives a sign-in address, or when the user says "log in to Tandem", "tandem login" or "Tandem is not reporting".
argument-hint: "[sign-in address] [--code]"
allowed-tools: Bash(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), PowerShell(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), Bash(/bin/sh *uv.sh* run --quiet --script *)
---

# Sign in to Tandem

Run the commands below through the plugin's launcher for this computer, which finds uv and runs the script with it: on Windows replace `<launcher>` with `powershell.exe -NoProfile -ExecutionPolicy Bypass -File "<skill base directory>/../../hooks/uv.ps1"`, on macOS and Linux with `/bin/sh "<skill base directory>/../../hooks/uv.sh"`.

1. Start the sign-in. When the user gives a sign-in address, such as `https://agent.example.com/apps/tandem` from the linking steps of a website, pass it as the value of `--portal` in place of the configured one; add `--code` when the user asks to sign in with a code. Keep `--url` as written:

   ```
   <launcher> run --quiet --script "<skill base directory>/../../scripts/login.py" start --url "${user_config.TANDEM_URL}" --portal "${user_config.TANDEM_LOGIN_URL}"
   ```

2. Tell the user what to do, depending on `mode` in the output:
   - `browser`: a browser window opens the sign-in page (`opened` is false when it could not); the user signs in there and the plugin is connected without anything to approve. Show `url` as well, so the user can open it in a browser on this computer if no window appeared.
   - `device`: ask the user to open `verification_uri_complete` in a browser on any device, sign in, check that the page shows the code `user_code`, and approve it within 10 minutes.
   - no `mode` and `ok` is false: pass on `error` and stop.

   Never ask for a token or a password.
3. Wait for the sign-in:

   ```
   <launcher> run --quiet --script "<skill base directory>/../../scripts/login.py" wait
   ```

   It returns after about 90 seconds at most. While the output has `pending` set to true, run the same command again. If the user reports that the sign-in page showed an error, or cannot use a browser on this computer, start again with `--code`.
4. Answer from the JSON output:
   - `ok` is true and `linked` is true (in claude.ai): tell the user that this claude.ai account now counts for `email`, and that Claude Code sessions in the cloud, Cowork and chat with this account are reported from the next session on: usage stats, and the conversations when Tandem's content upload is on; when `keyed` is false, add that the plugin in this workspace has no organization key yet, so nothing is reported until the Tandem administrator adds one. Ask the user to check on **My plugin** in Tandem that the newest token shows a claude.ai account: none means Tandem already counts this claude.ai account for another member, which the administrator can trace in the audit;
   - `ok` is true otherwise: tell the user they are signed in as `email` and that their usage is reported from now on, without a restart; the sessions of the last 30 days on this computer follow in the background from the next session start;
   - `ok` is false: pass on `error`.
