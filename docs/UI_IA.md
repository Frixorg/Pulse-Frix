# UI Information Architecture

The dashboard is a **first-class product**, not a generic admin panel. It should
feel professional, modern, clean, technical, and fast — information-dense without
being overwhelming. An operator should understand infrastructure state in **~5
seconds**.

Prioritize: **status · health · trend · action**. Avoid excessive gradients,
meaningless animation, giant cards, clutter, and decorative graphics.

Reference implementation: [`apps/dashboard`](../apps/dashboard).

---

## Navigation

```text
Dashboard · Servers · Stack · Domains ·
Network · Storage · Databases · Cleanup · Logs · Routines · SSH · Alerts · Metrics ·
Security · Settings
```

---

## Main dashboard (overview)

Answers "Is my infrastructure healthy?" immediately. The top row holds the
server's **health and uptime**, rings for **CPU, RAM and Disk**, and network
received and sent. Then four cards that open their page: **Services, Containers,
Domains, Alerts**. Each shows one total, and names a problem only when there is
one.

Then live graphs (CPU, Memory, Network, Disk, Load) and a recent-events feed.

## Server page

OS/CPU/RAM/disk summary; health badge; usage bars; RX/TX. Time ranges: `1h, 6h,
24h, 7d, 30d, custom`.

## Metrics

One sentence says whether anything is under pressure. Six tiles (CPU, memory,
disk, network, disk activity, load) pick what the large chart shows. Below it:
which containers use the most, how many days the disk lasts at this week's pace,
and the busiest hours of the last seven days.

## Cleanup

What looks unused and how much space it holds, one row per thing, with how sure
Pulse is. "I need this" hides a row in that browser. Pulse never removes
anything itself.

## Service page

Per-service page with only the metrics that actually exist (never invented).
Example (PostgreSQL): status, uptime, connections, queries/sec, cache hit ratio;
CPU/memory/connections/latency/errors graphs.

## Container page

Status, image, uptime, CPU, memory, network RX/TX, restarts, health — plus logs,
**redacted** environment, mounts, networks, ports, health checks, dependencies.

## Domains

Per domain: online state, HTTP status, latency, TLS validity, days-to-expiry.

## Service topology

A graph generated from real discovery data (never invented):

```text
Internet → Nginx → { Frontend, API → { PostgreSQL, Redis } }
```

Dependency-aware: shows when a service is down while its dependencies are healthy.

## Routines view

One card per routine for the selected server: its folder, its steps and how the
last run went. **Run** opens the run: steps as a timeline, the running step's log
underneath, and the result. Closing it does not stop the run. A server that is
not connected yet shows the connect form first. Hidden from viewers.

## Security view

A radar with one slice per area (logins, open doors, containers, encryption, websites).
Every problem is a dot: the closer to the middle, the more urgent. The score in the
middle starts at 100, and a serious problem caps it.

Below it is one list, most urgent first. A finding opens with what it means, where it was
seen, a fix to paste and a command that shows whether it worked. **I'm fine with this**
moves it out of the list; it comes back when it shows up somewhere new.

**Everything checked** lists each check and what it looked at. One that had nothing to look
at says why, rather than counting as passed. Pulse **never changes** anything here.

**Export** (Markdown, CSV, JSON) writes exactly what is on screen, filters included.

## Cleanup view

What looks unused, as bubbles sized by what each would give back, and as a list. An item
opens with the evidence and commands to look at and remove it. **Keep** sets it aside.
Pulse removes nothing itself.

## Remembered on every device

The last server, tabs, ranges, filters, theme, kept and accepted items, and the order and
colours of the Stack containers belong to the account. SSH hosts and reduced motion stay on
the device.

---

## First-run experience

An account without a server sees one page: a picture of the server's cable on its
way to Pulse, and three steps of which one is open at a time.

1. **Get into your server:** builds the `ssh` command from the address.
2. **Check that Docker is there:** with the commands to install it.
3. **Run the connect command:** the key is already in it, with the time it has left.

The page notices the server by itself, plugs the cable in and shows what was found.
A self-hosted Pulse first waits for the server it runs on, which connects without
any of this. **Add server** on the Servers page is the same guide in a dialog.

### Permission transparency

Before requesting privileged access the UI explains what Pulse will inspect
(Docker metadata, system metrics, service status, network info) and what it will
**not** do (modify apps, access secrets, modify databases, change firewall). The
copy must accurately reflect the implementation.

---

## Error UX

Never show `ERROR 500`. Show actionable messages, e.g.:

```text
Docker monitoring unavailable
Pulse could not access the Docker API.
Possible reason: Docker socket permissions.
Your existing Docker services are unaffected.
[View diagnostics]
```

---

## Live data, responsiveness & performance

- Live updates via WebSocket/SSE; update individual components (`CPU 72% → 74%`),
  never full-page reloads.
- Responsive for Desktop (primary), Laptop, Tablet, Mobile. Mobile still shows
  server health, service health, alerts, and critical metrics.
- Stays responsive with 100+ services / 500+ containers via pagination,
  aggregation, sampling, lazy loading, virtualized lists, and caching. Never ship
  massive datasets to the browser.

---

## Design tokens

Consistent tokens (color, spacing, typography, radius, elevation) live in
`apps/dashboard/src/styles/tokens.css` and drive a dark, technical theme. Status
colors: healthy (green), degraded (amber), down (red), unknown (grey).
