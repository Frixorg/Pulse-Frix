# Routines

A routine is a list of commands you save for one server and run with one click,
from the dashboard or from the Telegram bot. The usual one is a redeploy: go to
`apps/my-site`, `git pull`, then `./deploy.sh`.

## Set up

1. Open **Routines** and connect the server. Sign in once with a password, a
   private key, or the key the SSH page saved in your browser.
2. Pick a suggested project (Pulse looks for git checkouts in the home folder,
   `/opt`, `/srv` and `/var/www`), or choose **New routine**.
3. Press **Run**.

The API needs `PULSE_SESSION_SECRET` set to at least 32 random characters
(`openssl rand -hex 32`). If you change it later, connect your servers again.

## How a run works

- Each step runs in the routine's folder, in a login shell, with no terminal.
  Questions cannot be answered, so use flags such as `-y`.
- A step stops at its first failing line. The steps after a failed one do not run.
- A step sees what `~/.profile` sets up. Tools that are only set up in
  `~/.bashrc` (often nvm) may be missing; load them in the step.
- The commands run on the server on their own, not inside Pulse's connection. A
  dropped connection, a closed tab or a restart of Pulse does not stop them, so
  a routine can redeploy Pulse itself. Pulse reads along and catches up.
- **Stop** ends the commands and what they started. What they already did stays.
- The same routine cannot run twice at the same time.
- While it runs, the script and log are in `~/.pulse/runs` on the server,
  readable by that user only. They are removed when it ends.
- Pulse keeps the last 50 runs per server, with up to 64 KB of output per step.

### Pulling when files changed on the server

A plain `git pull` in a routine sets local changes aside, pulls, and puts them back. If they
clash with the update, the routine stops and names the files. The changes stay saved in
`git stash`; run the routine again to deploy without them.

## From Telegram

1. Set up the bot ([TELEGRAM.md](./TELEGRAM.md)).
2. On **Routines**, choose **Use from Telegram**, then **Link my Telegram**, and
   press **Start** in the bot.
3. Send `/routines`. Pick a server and a routine, then **Run now**.

One message shows the progress and a new one tells you the result.

Only a private chat with the bot can run routines, and only from a Telegram
account linked to an owner or admin. The role is checked on every press. Being a
member of the alerts channel gives no access. Turn off **Allow from Telegram** to
keep a routine out of the bot. Whoever controls a linked Telegram account can run
its routines, so protect that account with two-step verification.

Log lines that look like passwords or tokens are masked in Telegram messages.
That is best effort: do not print secrets in a routine.

## What Pulse stores

Unlike the SSH console, routines need standing access, because nobody is there to
type a password when the bot starts one. It is opt-in per server:

- The login you type is used once and not stored.
- Pulse creates a separate key, adds it to that user's `authorized_keys` (comment
  `pulse-routines@<server>`), and stores the private half encrypted with
  AES-256-GCM under a key derived from `PULSE_SESSION_SECRET`. The API never
  returns it. The server's host key is pinned.
- Someone with both the database and that secret can sign in as that user. Keep
  them apart, and connect a user with only the rights your routines need.
- **Disconnect** deletes the key and removes it from the server. If the server
  does not answer, Pulse says so; delete the line from `authorized_keys` yourself.
- Creating, editing, running, stopping and connecting are in the audit log, with
  who did it, but without the commands or output.

Routines need the `ssh.exec` permission (owner or admin). `PULSE_SSH_CONSOLE=false`
turns them off together with the SSH console.
