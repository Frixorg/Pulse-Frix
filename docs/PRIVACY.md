# Privacy & Telemetry

Pulse collects only what is necessary to monitor your infrastructure. This document
states **exactly** what is collected, especially in cloud mode.

## What Pulse collects

In both modes, the agent gathers:

- CPU metrics
- memory metrics
- disk metrics
- network metrics
- service metadata (names, images, ports, status)
- container metadata
- health information

In **self-hosted** mode this data never leaves your VPS.

In **cloud** mode this data is transmitted (over TLS, redacted) to `pulse.frix.me`
and shown in your dashboard.

## What Pulse does NOT collect or send

- environment variables
- application secrets
- private keys
- file contents
- database contents

These are never transmitted unless a **future** feature is explicitly designed and
authorized for it — and even then, behind opt-in flags with audit and redaction.

## Secret redaction

A mandatory redaction layer runs **in the agent**, before anything is logged,
stored, transmitted, or displayed. For example:

```text
DATABASE_URL=postgres://user:password@host/db
        ↓
DATABASE_URL=postgres://user:***REDACTED***@host/db
```

Redaction covers connection strings, secret-like env names, PEM blocks, JWTs, cloud
credentials, and common token formats.

## Telegram alerts

Nothing is sent to Telegram until someone with permission to manage alerts connects
a chat. From then on Pulse posts to that chat: alert names and what triggered them,
server hostnames, CPU/RAM/disk percentages, and container counts. Everyone in the
chat can read them. The bot receives messages addressed to it and
posts in channels it is added to; Pulse does not store them. Disconnecting stops it at once. See [TELEGRAM.md](./TELEGRAM.md).

The profile photo and name come from the account you sign in with (Google or
Telegram). Pulse stores the photo's address and serves the image itself, so other
sites are not contacted by your browser.

## Routines

If you connect a server for [routines](./ROUTINES.md), the control plane stores an
SSH key for it, encrypted, plus your saved commands and the output of recent runs.
Runs started from Telegram send step names, the last log lines and the result to
your private chat with the bot, so they pass through Telegram. If you link your
Telegram account, its numeric id and first name are stored until you unlink it.

## SSH console

If you use one-click SSH setup and leave the key saved, the control plane stores that
key for you, encrypted, together with the host, port and username. **Forget** on the
SSH page deletes it. See [SSH_CONSOLE.md](./SSH_CONSOLE.md).

## Data control

- **Self-hosted:** you own all data; retention is configurable; `installer/uninstall.sh`
  removes it.
- **Cloud:** you can delete a server (and its data) from your dashboard and revoke
  its agent identity.

## Logs

Logs are structured JSON and **never contain secrets**. Logs shown in the UI are
redacted and escaped (never rendered as raw HTML).

## Domain previews

Opening the **Domains** page makes the Pulse API request each domain the server publishes, to read
its status, title and certificate. Your browser then loads sites that allow framing directly, as if
you had visited them, without a referrer. Nothing is sent to a screenshot service.
