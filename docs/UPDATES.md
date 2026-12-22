# Updating Pulse

When there is a new version, **Update available** shows at the top of the
dashboard. It opens **Settings → Updates**, with what is new and a button for
each server.

| | What the button updates | Compared with |
| --- | --- | --- |
| The server a self-hosted Pulse runs on | dashboard, API and agent | the newest version on GitHub |
| Any other server | its agent | the version of the Pulse it reports to |

Pulse Cloud itself is updated by whoever runs it, with `./deploy.sh`. After that
its users see the update for their own servers.

## The button

It needs a way to sign in to the server. The first time, Pulse asks for an SSH
login, uses it once and installs a key of its own, the same one
[routines](./ROUTINES.md) use. After that it is one click. The user has to be
root, or able to use `sudo` without a password.

Without that, run this on the server. It does exactly the same:

```bash
curl -fsSL https://raw.githubusercontent.com/Frixorg/Pulse-Frix/main/installer/update.sh | sudo bash
```

Versions before 0.2.0 have no Updates page, so they need this command once.

## What happens

`installer/update.sh` works in this order:

1. **Download** the new version to `/opt/pulse/src`.
2. **Back up** the database and the `.env` to `/opt/pulse/backups`. The five
   newest are kept.
3. **Build** the new version while the old one keeps running. If the download,
   the backup or the build fails, nothing has changed.
4. **Switch** the Pulse containers. The dashboard is away for a few seconds.
5. **Check** that the new version runs and answers. If it does not, the previous
   images and `.env` go back in place, and the page says why.

Accounts, servers, history, settings, secrets, the port and each agent's identity
stay. Only containers named `pulse-*` are touched.

The update runs on the server by itself, so closing the page, losing the
connection or the restart of the API does not stop it halfway.

## Restoring a backup

Only needed if data itself was damaged. This replaces everything Pulse has
stored with the backup:

```bash
cd /opt/pulse
docker stop pulse-api
docker exec pulse-postgres psql -U pulse -d postgres -c 'DROP DATABASE pulse' -c 'CREATE DATABASE pulse'
gunzip -c backups/database-<date>.sql.gz | docker exec -i pulse-postgres psql -q -U pulse pulse
docker start pulse-api
```

## Turning the check off

A self-hosted Pulse reads one public file from GitHub every six hours at most,
while someone has the dashboard open. It sends nothing about you or your servers.
`PULSE_UPDATE_CHECK=false` in `/opt/pulse/.env` turns that off.

## Publishing a version

Add an entry at the top of `apps/api/internal/release/releases.json` in the
change that goes to `main`. That entry is the version number, the list people
read under "What's new", and what makes the update show up. Without it nobody is
told.

An update that is undone leaves the new database schema in place, so migrations
may only add things: an older API has to keep working with them.
