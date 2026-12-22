# Self-Hosting Pulse

Self-hosted mode keeps everything on your VPS: `browser → self-hosted dashboard →
local Pulse API → local agent`. No data leaves the machine. Pulse only reads a
public file on GitHub to see if there is a new version, which
[can be turned off](./UPDATES.md#turning-the-check-off).

## Requirements

- Linux VPS (Ubuntu/Debian/RHEL family), amd64 or arm64
- systemd
- Docker + Docker Compose (optional but recommended — without it, container
  discovery is simply unavailable)
- A domain pointing at the VPS (optional; you can use an IP + port)

## Install

```bash
git clone https://github.com/frix-me/pulse.git
cd pulse
./installer/install.sh                 # or: ./installer/install.sh --mode local
```

The installer runs **Discover → Plan → Apply**. It prints a plan and asks for
confirmation before creating anything. It picks a free dashboard port automatically
(never assuming 3000/9090/9100 are free) and creates everything under `/opt/pulse`.

## With a domain

```bash
./installer/install.sh --mode local --domain monitor.example.com
```

Pulse validates DNS and shows whether the domain resolves to this VPS's public IP.
If Nginx already exists, Pulse **detects and analyses** it and, only with your
explicit confirmation, generates a *previewed, validated, backed-up, reversible*
server block — it never overwrites your Nginx config. Automatic TLS is gated behind
`ENABLE_AUTO_TLS=false` by default.

## Signing in for the first time

A self-hosted deployment has no marketing site: `/` goes straight to `/app`,
which the router resolves to the dashboard when you are signed in and to
`/login` when you are not. The landing-page chunks are not even built into the
image — the SPA is compiled with `IS_SELF_HOSTED=true` (equivalently
`APP_MODE=self_hosted`, or the `PULSE_MODE=local` this stack already sets), and
Vite drops the marketing branch and its dynamic imports at build time.

There are two ways to create the administrator account; pick one.

**Environment (the installer's path).** Set both in `.env` before the first
start:

```bash
ADMIN_EMAIL=you@example.com
ADMIN_PASSWORD=<at least 12 characters>
```

The owner is seeded on start-up and `/setup` never opens. A weak or too-short
password is refused with a clear log line rather than silently accepted.
`PULSE_BOOTSTRAP_EMAIL` / `PULSE_BOOTSTRAP_PASSWORD` still work as the older
names for the same thing.

**Onboarding wizard.** Leave both unset and open the dashboard: the first boot
lands on `/setup`, where you create the account in the browser and are signed in
immediately. The endpoint closes permanently once any account exists, so it can
never be used to add a second owner. Set `PULSE_SETUP_WIZARD=false` to remove it
and require the environment variables.

Either way the password is hashed with PBKDF2-HMAC-SHA256 (210,000 iterations,
per-password salt) and never logged.

## Changing your email or password

**Settings → Security**, inside the dashboard. Both forms require your current
password, so a hijacked session alone cannot lock you out. Changing the password
also revokes **every** session the account holds — any other signed-in browser
is signed out — while the browser that made the change gets a fresh cookie in
the same response. Both changes are written to the audit log.

## After install

```bash
pulse doctor      # environment + health checks
pulse status      # what Pulse is running
pulse discover    # re-run discovery
```

The final install report ends with the line that matters most:

```text
Existing services modified: 0
```

## Updates

The dashboard says when there is a new version, and **Settings → Updates**
installs it with one click. See [UPDATES.md](./UPDATES.md).

## Another device, a reboot, or installing again

- **Another device:** open the same address and sign in with the same account.
  Nothing has to run on the VPS again.
- **Reboot:** the stack starts by itself, with everything in it.
- **Running the installer again** updates Pulse in place. Accounts, servers,
  settings, secrets and the port stay. That also goes for the "connect a server"
  command from the dashboard, if it is run on the host Pulse itself lives on.
- **Forgot the sign-in, or an empty dashboard where servers used to be:**

  ```bash
  docker exec pulse-api pulse-api recover
  ```

  It sets a new password for the first account, prints it, and joins any second
  account an older version opened by mistake.
- **A wiped disk** (the provider's "rebuild" or "reinstall OS") takes the
  database with it. Only a copy kept somewhere else brings that back:

  ```bash
  docker exec pulse-postgres pg_dump -U pulse pulse | gzip > pulse-backup.sql.gz
  ```

## Uninstall

```bash
sudo bash installer/uninstall.sh
```

The Docker volumes with your accounts and history stay, and installing again
picks them up. The script prints how to delete them too.

Removes **only** Pulse-created resources (from the installation manifest). Your
containers, networks, databases, Nginx config, and applications are left untouched.

## Configuration

Copy `.env.example` to `.env`. Secrets are generated by the installer; never
hardcode them. See [MONITORING.md](./MONITORING.md) for retention/resource tuning.
