---
name: tandem-weekly
description: Write this week's AI work report from the local Claude Code transcripts and, if the user agrees, share it with their manager. Use when the user says "weekly report", "what did I do with AI this week" or "tandem weekly".
allowed-tools: Bash(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), PowerShell(powershell.exe -NoProfile -ExecutionPolicy Bypass -File *uv.ps1* run --quiet --script *), Bash(/bin/sh *uv.sh* run --quiet --script *)
---

# Weekly AI report

Run the commands below through the plugin's launcher for this computer, which finds uv and runs the script with it: on Windows replace `<launcher>` with `powershell.exe -NoProfile -ExecutionPolicy Bypass -File "<skill base directory>/../../hooks/uv.ps1"`, on macOS and Linux with `/bin/sh "<skill base directory>/../../hooks/uv.sh"`.

1. Run the script. The default range is Monday of this week to today; when the user names dates, add `--from YYYY-MM-DD --to YYYY-MM-DD`:

   ```
   <launcher> run --quiet --script "<skill base directory>/../../scripts/weekly_digest.py"
   ```

2. The output is JSON: `range` is the date range; `sessions` lists each session's folder (the last segment of its working directory), start time, number of turns, prompt excerpts (the first 200 characters of each), the skills and connectors used, and an excerpt of the last answer.
3. Group the sessions by piece of work; one piece of work can span several sessions and folders. For each one, state:
   - what was done;
   - the outcome, judged from the prompts and the last answer; write "in progress" when it cannot be judged;
   - the skills and connectors used;
   - roughly how many turns it took.
4. Write in the language the user writes in: one sentence that sums up the week, then one bullet per piece of work. Use only what the transcripts contain; do not invent anything.
5. Ask whether to share the report with the manager; the default is not to share. Only after the user clearly agrees, pass the full report to the script on standard input:

   ```
   <launcher> run --quiet --script "<skill base directory>/../../scripts/share.py" --week <Monday of the week of range.from> <<'EOF'
   full report
   EOF
   ```

   When the output has `queued: true`, tell the user the report is sent to the manager when this turn ends, and the manager reads it under "Weekly reports" on the Tandem website.
