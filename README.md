<div align="center">

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="./docs/brand/readme-hero-still.svg">
  <img src="./docs/brand/readme-hero.svg" alt="PulseFrix. Observe everything. Change nothing." width="100%">
</picture>

<br>

**PulseFrix finds everything running on your server, shows it on one screen, and tells you when something breaks.**

[![CI](https://github.com/Frixorg/Pulse-Frix/actions/workflows/ci.yml/badge.svg)](https://github.com/Frixorg/Pulse-Frix/actions/workflows/ci.yml)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-5b9df5.svg)](./LICENSE)
[![Agent and API: Go](https://img.shields.io/badge/agent%20%2B%20api-Go-00ADD8.svg)](./agent)
[![Dashboard: Vue 3](https://img.shields.io/badge/dashboard-Vue%203%20%2B%20TS-42b883.svg)](./apps/dashboard)
[![Safety model](https://img.shields.io/badge/safety-observe--first-c7f542.svg)](./docs/SAFETY_MODEL.md)

[**Quick start**](#quick-start) · [What you get](#what-you-get) · [How it stays safe](#how-it-stays-safe) · [How it works](#how-it-works) · [Docs](#documentation) · [Contribute](./CONTRIBUTING.md)

</div>

---

## Nothing to set up

Run one command. A small Go **agent** looks around the server, read-only, and the dashboard fills itself in. You never list what to watch.

| 📦 Containers | 🌐 Websites | 🗄️ Databases | 🚪 Open ports | 🔒 Certificates | 💾 Disks | 📜 Logs |
|:---:|:---:|:---:|:---:|:---:|:---:|:---:|
| with their projects, CPU and memory | from your reverse proxy | Postgres, MySQL, Redis, Mongo and more | with owner and reach | issuer and days left | and what fills them | live, searchable |

## Quick start

Pick where the dashboard lives. The agent is the same in both.

| | ☁️ **PulseFrix Cloud** | 🏠 **Self-hosted** |
|---|---|---|
| Dashboard | [pulse.frix.me](https://pulse.frix.me) | on your own server |
| Best for | several servers | one server, full control |
| Your data | sent to PulseFrix Cloud ([what exactly](./docs/PRIVACY.md)) | never leaves the machine |
| Inbound ports | none, the agent dials out | one, for the dashboard |

You need a Linux server with systemd. Docker is recommended.

### ☁️ Cloud

1. Sign in at [pulse.frix.me](https://pulse.frix.me) and add a server. The guide gives you a short-lived key.
2. Run this on the server:

   ```bash
   git clone https://github.com/Frixorg/Pulse-Frix.git
   cd Pulse-Frix
   sudo PULSE_API_URL=https://pulse.frix.me \
     bash installer/install.sh --mode cloud --enrollment-token <your-key>
   ```

3. Keep the page open. It notices the server by itself.

### 🏠 Self-hosted

```bash
git clone https://github.com/Frixorg/Pulse-Frix.git
cd Pulse-Frix
sudo bash installer/install.sh
```

The installer shows a plan and asks before it creates anything. At the end it prints the address, an email and a password. **The password is shown once**, so save it.

Using a domain? Add `--domain monitor.example.com`, then put a web server with HTTPS in front. PulseFrix never edits yours, so [the guide shows what to add](./docs/SELF_HOSTING.md#with-a-domain).

> [!TIP]
> Want to look first? `sudo bash installer/install.sh --dry-run` shows the plan and stops there.

## What you get

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="./docs/brand/readme-flow-still.svg">
  <img src="./docs/brand/readme-flow.svg" alt="Traffic flowing between the internet and your server" width="100%">
</picture>

### 👀 See

| Page | What it tells you |
|------|-------------------|
| **Dashboard** | Is my server healthy? Live CPU, memory, disk and traffic, plus a map of what talks to what |
| **Stack** | Everything that runs, grouped by project: containers, system services, runtimes and ports |
| **Domains** | Every site, where it points, and when its certificate expires |
| **Network** | Traffic in and out as it moves, for each interface and Docker network |
| **Storage** | What fills the disk, down to the project that put it there |
| **Databases** | Every database found, by port and by container image |
| **Metrics** | CPU, memory, disk, network and load together, from 1 hour to 30 days |
| **Logs** | Live logs from any container. Scroll up to read and they wait for you |

### 🔔 Know

| Page | What it tells you |
|------|-------------------|
| **Alerts** | Your own rules for metrics and stopped containers, on screen and in [Telegram](./docs/TELEGRAM.md) |
| **Security** | Weak logins, exposed ports, risky containers. Each finding says how to fix it |
| **Cleanup** | What looks unused, with the evidence and the space you would get back. It removes nothing |

### ⚡ Act, only when you say so

| Page | What it does |
|------|--------------|
| **SSH** | A real terminal in the browser, with your own login. [More](./docs/SSH_CONSOLE.md) |
| **Routines** | Saved commands such as "Redeploy my site", one click away, also from Telegram. [More](./docs/ROUTINES.md) |
| **Updates** | New versions of PulseFrix with one click: a backup first, and a way back. [More](./docs/UPDATES.md) |

## What's new

**Just added**

- Logs hold still while you read, and a button says how many new lines are waiting.
- The dashboard, menu and page titles are redesigned for phones.
- A new logo wave, and a landing page that starts with one clear screen.

**0.3.0**

- Connecting a server is a short guide that tells you when the server has arrived.
- The documentation is part of the dashboard, with search and a setup guide that fills in your domain.

**0.2.0**

- Update PulseFrix from the dashboard.
- Servers and SSH access follow your account to every device.

## How it stays safe

Every install takes three steps, and nothing is written before you agree:

```mermaid
flowchart LR
    A["🔍 <b>Discover</b><br/>read-only look"] --> B["📋 <b>Plan</b><br/>every change, in words"]
    B --> Q{"You agree?"}
    Q -- yes --> C["✅ <b>Apply</b><br/>that plan, nothing else"]
    Q -- no --> D["🚪 Stop<br/>nothing changed"]
```

| It reads | It never |
|----------|----------|
| Docker state, stats and logs | changes, restarts or removes your containers |
| CPU, memory, disks, processes and ports | opens a firewall port |
| Web server config and certificates | edits your web server or app config |
| SSH server settings | changes SSH settings |
| Which databases are there | touches the data in them |

The agent has a fixed list of things it can read and **never takes a command from the dashboard**. SSH, routines and one-click updates do not go through it: they use an SSH login that you provide, and run what you start.

Secrets are removed before anything leaves the server. Access to the Docker socket is powerful, so read [what that means](./SECURITY.md#the-docker-socket-please-read) before you install.

[Safety model](./docs/SAFETY_MODEL.md) · [Privacy](./docs/PRIVACY.md) · [Threat model](./docs/THREAT_MODEL.md)

## How it works

```mermaid
flowchart LR
    You(["👤 You"]) --> UI["<b>Dashboard</b><br/>Vue 3 + TypeScript"]
    UI --> API["<b>API</b><br/>Go"]
    API --- PG[("PostgreSQL")]
    API --- PM[("Prometheus")]
    API --> TG["Telegram"]
    subgraph Server ["🖥️ Your server"]
        Agent["<b>Agent</b><br/>Go, read-only"] -. reads .-> Things["Docker · OS · web server<br/>certificates · SSH settings"]
    end
    Agent == "signed, outbound" ==> API
```

| Folder | What is in it |
|--------|---------------|
| [`agent/`](./agent) | The agent, its detectors and the `pulse` command. Go standard library only |
| [`apps/api/`](./apps/api) | The API: accounts, alerts, routines, SSH |
| [`apps/dashboard/`](./apps/dashboard) | The dashboard and the landing page |
| [`installer/`](./installer) | Install, update and uninstall |
| [`monitoring/`](./monitoring) | Prometheus, exporters and Grafana |
| [`docs/`](./docs) | The guides, also shown at `/docs` in the dashboard |

## Documentation

| Get started | Use it | Understand it |
|-------------|--------|---------------|
| [Host it yourself](./docs/SELF_HOSTING.md) | [What it finds](./docs/DISCOVERY.md) | [Architecture](./docs/ARCHITECTURE.md) |
| [What the installer does](./docs/INSTALL.md) | [Metrics and history](./docs/MONITORING.md) | [REST API](./docs/API.md) |
| [Updates](./docs/UPDATES.md) | [Telegram alerts](./docs/TELEGRAM.md) | [Agent protocol](./docs/AGENT_PROTOCOL.md) |
| [Troubleshooting](./docs/TROUBLESHOOTING.md) | [Routines](./docs/ROUTINES.md) · [SSH](./docs/SSH_CONSOLE.md) | [Roadmap](./docs/ROADMAP.md) |

## Contributing

Bug reports, ideas and pull requests are welcome. [CONTRIBUTING.md](./CONTRIBUTING.md) gets the dashboard running on your machine in a few commands.

Found a security problem? Please [report it privately](./SECURITY.md#reporting-a-vulnerability).

## License

[GPL-3.0](./LICENSE)
