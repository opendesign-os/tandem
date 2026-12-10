---
name: tandem-find
description: Search earlier Claude Code conversations on this computer, find the session and give the command to continue it. Use when the user says "find the conversation where…", "which session was that … in" or "tandem find".
allowed-tools: Bash(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), PowerShell(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), Bash(/bin/sh *uv.sh* run --quiet --script *)
---

# Find an earlier conversation

Run the commands below through the plugin's launcher for this computer, which finds uv and runs the script with it: on Windows replace `<launcher>` with `powershell.exe -NoProfile -ExecutionPolicy Bypass -File "<skill base directory>/../../hooks/uv.ps1"`, on macOS and Linux with `/bin/sh "<skill base directory>/../../hooks/uv.sh"`.

1. Turn the request into 1–3 keywords and, if the user gives one, a date range. Keywords of 3 or more characters match best.
2. Run:

   ```
   <launcher> run --quiet --script "<skill base directory>/../../scripts/find.py" --query "keyword1 keyword2" --from YYYY-MM-DD --to YYYY-MM-DD --limit 10
   ```

   Leave out `--from` and `--to` when there is no date range. The first run builds the index and takes longer.
3. The output is a JSON array with one item per session: `session_id`, `folder` (the last segment of `cwd`), `started_at`, `cwd` and the matching `snippets`.
4. Pick the 1–3 most relevant sessions, say in one sentence each what was being done, and give the command to continue it: `cd <cwd>; claude --resume <session_id>`. With no results, suggest other keywords or a wider date range.
