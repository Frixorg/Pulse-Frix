# Contributing to PulseFrix

Thanks for helping. PulseFrix makes one promise, **observe everything, change nothing**, and every change is judged by it.

> [!IMPORTANT]
> Ask this before you open a pull request: **could this unexpectedly change or break someone's production server?**
>
> If yes, make it read-only, isolated, explicitly approved by the user, backed up and reversible. Otherwise it cannot be merged. The [golden rules](./docs/SAFETY_MODEL.md#golden-rules) have no exceptions.

```mermaid
flowchart LR
    A["💬 Open an issue<br/>for anything big"] --> B["🌿 Branch<br/>from main"] --> C["🛠️ Change<br/>+ tests"] --> D["✅ Run<br/>the checks"] --> E["🚀 Pull request<br/>what, and why it is safe"]
```

## Find your way

| I want to change… | Look in | You need |
|-------------------|---------|----------|
| A page, the landing page, the logo | `apps/dashboard/` | Node 20+ |
| The API, alerts, routines, sign-in | `apps/api/` | Go 1.22+ |
| What gets discovered | `agent/internal/discovery/` | Go 1.22+, Linux to see real results |
| Installing, updating, removing | `installer/` | Bash, a throwaway Linux machine |
| A guide | `docs/` | any text editor |

## Run it on your machine

You need two terminals. No database is needed: without extra build tags the API keeps everything in memory and forgets it when it stops.

**1. The API**, on port 8080:

```bash
cd apps/api
PULSE_SESSION_SECRET=only-for-development-never-on-a-server go run ./cmd/pulse-api
```

In PowerShell, set the variable first: `$env:PULSE_SESSION_SECRET = "only-for-development-never-on-a-server"`.

**2. The dashboard**, on port 5173. It passes `/api` on to the API:

```bash
cd apps/dashboard
npm ci
npm run dev
```

Open <http://localhost:5173/login>. The first visit asks you to create an account.

Working on the landing page or the docs pages only? The dashboard alone is enough.

**See what the agent finds**, without sending it anywhere:

```bash
cd agent
go run ./cmd/pulse discover
```

[DEVELOPMENT.md](./docs/DEVELOPMENT.md) covers the rest: PostgreSQL, the monitoring stack and a pretend server to test against.

## Check your change

| Changed | Run | Blocks the merge |
|---------|-----|:---:|
| Agent | `cd agent && go vet ./... && go test ./...` | yes |
| API | `cd apps/api && go vet ./... && go test ./...` | yes |
| Dashboard | `cd apps/dashboard && npm run build:strict` | the build does; fix type errors too |
| Installer or discovery | `make test-nondestructive` (Linux) | yes |

`make lint && make test` runs the Go checks and the dashboard type check together.

For something people see, also look at it on a phone-sized screen, in the light and dark themes, and with reduced motion turned on. Add a screenshot or a short recording to the pull request.

## Rules for code

**Everywhere**

- Never commit keys, tokens or passwords. CI scans for them.
- Pin dependencies and commit the lockfile. Think twice before adding one.
- Do not run scripts from the internet that are not pinned to a version.

**Agent and API**

- Send anything a user can see through the redaction layer. Never log secrets.
- Use SQL parameters, argument lists instead of shell strings, resolved paths, and the SSRF guard for requests the server makes.
- The agent uses the Go standard library only. It never takes a command from the API.
- Add tests for discovery, for anything that protects a user's server, and for API handlers.
- Database migrations may only add things: an update that is undone runs the older API on the new schema.

**Dashboard**

- Reuse what is in `src/components/` and the colours in `src/styles/tokens.css`.
- New data must not interrupt people. Do not move the page, close a menu or clear what they are reading.
- Animate only what explains something, and hold still when `calm()` in `src/lib/theme.ts` says so.
- Everything has to work with a keyboard and have a name for screen readers.
- Write short, plain sentences.

## Docs and versions

- **Guides:** every file in `docs/` is also a page at `/docs`. Its place and short name are in `apps/dashboard/src/lib/docs.ts`.
- **Attack surface:** if your change adds a way in, update [THREAT_MODEL.md](./docs/THREAT_MODEL.md).
- **Versions:** a change people should get as an update adds an entry at the top of `apps/api/internal/release/releases.json`. Without it, nobody is told. See [Publishing a version](./docs/UPDATES.md#publishing-a-version).

## Commits and pull requests

- Name branches `feat/…`, `fix/…` or `docs/…`.
- Start the commit with what it does, as an instruction: `Hold live logs while reading`. A prefix such as `fix:` is fine but not required.
- Keep a pull request to one subject. Say **what** changed and **why it is safe**.
- Changes to the installer, the agent's abilities, Docker socket access or the agent protocol need a maintainer's review and a passing non-destructive test.

## Security problems

Do not open a public issue. Write to **security@frix.me**. [SECURITY.md](./SECURITY.md) says what to include.

## License

By contributing you agree that your work is published under [GPL-3.0](./LICENSE).
