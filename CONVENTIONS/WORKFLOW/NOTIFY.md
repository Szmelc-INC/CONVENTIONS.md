---
id: conventions.workflow.notify
---
# Notifications
> Load when: a job runs > ~10 min, or a failure needs a human.

- Tool: `{{profile.notification_tool}}` (`-h` for help). Embed with outcome title; `-s ok|fail|warn|run`; fields `-F "k|v"`; links `-b "label|url"`.
- Send on long-job start + end, and on failures needing a human.
- `-p` pings the owner: critical only.
- Webhooks and user IDs live in the tool's local config (`$DC_WEBHOOK` or the user config dir); never in a repo.
- A scrubbed copy also goes to a PUBLIC log channel (emails, keys, tokens, IPs redacted). Anything private or sensitive: pass `-P` (or `DC_PRIVATE=1`); messages naming a private SZTAB id or words like secret/password/sudo stay private automatically.
