#!/usr/bin/env bash
# =============================================================================
# Updates the Pulse on this host to the newest version: the whole stack of a
# self-hosted install, or just the agent of a server that is only monitored.
#
#   curl -fsSL https://raw.githubusercontent.com/Frixorg/Pulse-Frix/main/installer/update.sh | sudo bash
#
# The button on the dashboard's Updates page runs this same file.
#
#   download -> back up -> build -> switch -> check, or undo
#
# Everything that can fail for an ordinary reason (network, disk, a build) comes
# before the switch, while the old version still runs. If the new one does not
# come up, the old images and .env go back in place. Accounts, servers, history,
# settings and secrets live in Docker volumes and the .env, which are never
# recreated. Nothing that is not Pulse is touched.
# =============================================================================
set -euo pipefail

export PULSE_HOME="${PULSE_HOME:-/opt/pulse}"
SRC="$PULSE_HOME/src"
NEW="$PULSE_HOME/src.new"
OLD="$PULSE_HOME/src.old"
BACKUPS="$PULSE_HOME/backups"
TARBALL="${PULSE_UPDATE_TARBALL:-https://codeload.github.com/Frixorg/Pulse-Frix/tar.gz/refs/heads/main}"

step() { printf '==> %s\n' "$*"; }
# The dashboard shows the line that starts with "error:".
fail() { printf 'error: %s\n' "$*" >&2; exit 1; }

# ---- first half: runs from anywhere, fetches the new version ----------------
download() {
  [ "$(id -u)" = 0 ] || fail "run this as root, for example with sudo"
  local c
  for c in docker curl tar gzip; do command -v "$c" >/dev/null 2>&1 || fail "$c is not installed"; done
  docker info >/dev/null 2>&1 || fail "Docker is not running"
  docker compose version >/dev/null 2>&1 || command -v docker-compose >/dev/null 2>&1 || fail "Docker Compose is not installed"
  if [ ! -f "$PULSE_HOME/.env" ] && ! docker inspect pulse-api >/dev/null 2>&1; then
    fail "there is no Pulse in $PULSE_HOME to update. A Pulse Cloud control plane is updated with ./deploy.sh"
  fi
  mkdir -p "$PULSE_HOME" "$BACKUPS"
  chmod 700 "$BACKUPS"
  exec 9>"$PULSE_HOME/update.lock"
  if command -v flock >/dev/null 2>&1; then flock -n 9 || fail "another update is running on this server"; fi
  local free; free="$(df -Pk "$PULSE_HOME" | awk 'NR==2{print $4}')"
  [ "${free:-0}" -ge 3145728 ] || fail "less than 3 GB of disk space is free. Nothing was changed"

  step "Downloading the newest version"
  rm -rf "$NEW"; mkdir -p "$NEW"
  curl -fsSL --retry 3 "$TARBALL" | tar -xz -C "$NEW" --strip-components=1 \
    || fail "could not download the new version. Nothing was changed"
  [ -f "$NEW/installer/update.sh" ] && [ -f "$NEW/docker-compose.yml" ] \
    || fail "the download is incomplete. Nothing was changed"
  # From here on the new version updates itself in: it knows what it needs.
  PULSE_UPDATE_STAGE=2 exec bash "$NEW/installer/update.sh"
}

# ---- second half: runs from the new version ---------------------------------
declare -A OLD_IMAGE=() IMAGE_NAME=()

# remember keeps the images that run now, under a name that no cleanup removes.
remember() {
  local s
  for s in "$@"; do
    OLD_IMAGE[$s]="$(docker inspect -f '{{.Image}}' "$s" 2>/dev/null || true)"
    IMAGE_NAME[$s]="$(docker inspect -f '{{.Config.Image}}' "$s" 2>/dev/null || true)"
    if [ -n "${OLD_IMAGE[$s]}" ]; then docker tag "${OLD_IMAGE[$s]}" "$s:before-update" 2>/dev/null || true; fi
  done
}

switch_source() {
  rm -rf "$OLD"
  if [ -d "$SRC" ]; then mv "$SRC" "$OLD"; fi
  mv "$NEW" "$SRC"
}

compose() { ( cd "$1" && shift && $COMPOSE --env-file "$PULSE_HOME/.env" -p pulse "$@" ); }

undo() {
  step "The new version did not start: putting the previous one back"
  local s dir="$SRC"
  # These containers are about to go, and their last words with them.
  for s in "${!OLD_IMAGE[@]}"; do echo "--- $s"; docker logs --tail 15 "$s" 2>&1 || true; done
  cp -p "$BACKUPS/env-$STAMP" "$PULSE_HOME/.env"
  if [ -d "$OLD" ]; then rm -rf "$NEW"; mv "$SRC" "$NEW"; mv "$OLD" "$SRC"; fi
  for s in "${!OLD_IMAGE[@]}"; do
    if [ -n "${OLD_IMAGE[$s]}" ]; then docker tag "${OLD_IMAGE[$s]}" "${IMAGE_NAME[$s]}"; fi
  done
  compose "$dir" -f "$COMPOSE_FILE" up -d --no-build || true
  if "$1"; then fail "the update to $VERSION did not work, so Pulse went back to the version you had. Nothing was lost. The end of this log says why"; fi
  fail "the update to $VERSION did not work and the previous version did not start either. Your data is safe in the Docker volumes and in $BACKUPS"
}

steady() { # a container that runs now and is still the same run a little later
  local a b
  a="$(docker inspect -f '{{.State.Running}} {{.State.StartedAt}}' "$1" 2>/dev/null)" || return 1
  sleep 4
  b="$(docker inspect -f '{{.State.Running}} {{.State.StartedAt}}' "$1" 2>/dev/null)" || return 1
  [ "$a" = "$b" ] && [ "${a%% *}" = true ]
}
stack_answers() {
  local i port
  port="$(env_value "$PULSE_HOME/.env" DASHBOARD_PORT)"
  for i in $(seq 1 45); do
    if curl -fsS -m 5 "http://127.0.0.1:${port:-3210}/healthz" >/dev/null 2>&1; then steady pulse-api; return; fi
    if crash_looping pulse-api; then return 1; fi
    sleep 2
  done
  return 1
}
stack_ok() {
  stack_answers && [ "$(docker exec pulse-api pulse-api version 2>/dev/null)" = "$VERSION" ] && agent_ok
}
agent_ok() { steady pulse-agent; }

backup() {
  step "Saving a backup"
  if [ -f "$PULSE_HOME/.env" ]; then cp -p "$PULSE_HOME/.env" "$BACKUPS/env-$STAMP"; else : > "$BACKUPS/env-$STAMP"; fi
  chmod 600 "$BACKUPS/env-$STAMP"
  if [ "$1" = stack ]; then
    local file="$BACKUPS/database-$STAMP.sql.gz"
    docker start pulse-postgres >/dev/null 2>&1 || fail "the database is not there or does not start. Nothing was changed. To repair the install, run: sudo bash $NEW/installer/install.sh"
    local i
    for i in $(seq 1 30); do docker exec pulse-postgres pg_isready -q -U pulse && break; sleep 1; done
    ( umask 077; docker exec pulse-postgres pg_dump -U pulse pulse | gzip > "$file" ) \
      && gzip -t "$file" && [ "$(gzip -dc "$file" | tail -c 400 | grep -c 'dump complete')" -gt 0 ] \
      || { rm -f "$file"; fail "could not back up the database. Nothing was changed"; }
    echo "$file"
  fi
  # The five newest of each kind stay.
  local kind
  for kind in env database; do
    { ls -1t "$BACKUPS/$kind-"* 2>/dev/null || true; } | tail -n +6 | while IFS= read -r f; do rm -f -- "$f"; done
  done
}

update_stack() {
  COMPOSE_FILE=docker-compose.yml
  remember pulse-api pulse-dashboard pulse-agent
  backup stack
  step "Building version $VERSION. The old one keeps running"
  if [ ! -f "$PULSE_HOME/.env" ]; then : > "$PULSE_HOME/.env"; chmod 600 "$PULSE_HOME/.env"; fi
  compose "$NEW" -f "$COMPOSE_FILE" build || fail "could not build the new version. Nothing was changed"
  step "Switching over. The dashboard is away for a few seconds"
  switch_source
  bash "$SRC/installer/install.sh" --mode local --yes || undo stack_answers
  step "Checking the new version"
  stack_ok || undo stack_answers
}

update_agent() {
  COMPOSE_FILE=infrastructure/docker-compose.agent.yml
  remember pulse-agent
  backup agent
  step "Building version $VERSION. The old one keeps running"
  compose "$NEW" -f "$COMPOSE_FILE" build || fail "could not build the new version. Nothing was changed"
  step "Switching over"
  switch_source
  sed -i '/^PULSE_VERSION=/d' "$PULSE_HOME/.env"
  printf 'PULSE_VERSION=%s\n' "$VERSION" >> "$PULSE_HOME/.env"
  compose "$SRC" -f "$COMPOSE_FILE" up -d --no-build || undo agent_ok
  step "Checking the new version"
  agent_ok || undo agent_ok
}

install_new() {
  # shellcheck source=lib/common.sh
  source "$NEW/installer/lib/common.sh"
  if docker compose version >/dev/null 2>&1; then COMPOSE="docker compose"; else COMPOSE="docker-compose"; fi
  STAMP="$(date -u +%Y%m%d-%H%M%S)"
  VERSION="$(pulse_version "$NEW")"
  [ -n "$VERSION" ] || fail "the download has no version. Nothing was changed"
  export PULSE_VERSION="$VERSION"   # wins over the older one in the .env
  # Losing the connection or a time limit must not stop the switch halfway.
  trap '' HUP TERM INT
  if self_hosted_here; then update_stack
  elif [ -f "$PULSE_HOME/.env" ]; then update_agent
  else fail "there is no agent in $PULSE_HOME to update. A Pulse Cloud control plane is updated with ./deploy.sh"; fi
  rm -rf "$OLD"
  docker image prune -f --filter label=com.docker.compose.project=pulse >/dev/null 2>&1 || true
  step "Pulse is now on version $VERSION"
}

# Bash reads a piped script as it goes; a function makes sure it has all of it.
main() {
  if [ "${PULSE_UPDATE_STAGE:-}" = 2 ]; then install_new; else download; fi
}
main "$@"; exit
