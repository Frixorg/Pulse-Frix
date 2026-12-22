import type { Server } from "@/api/types";

/** What people call a server: their own name for it, else its hostname. */
export const serverName = (s?: Server | null) => s?.name || s?.hostname || s?.server_id || "Server";

/** Same threshold the status reports use. */
export function isOffline(s: Server): boolean {
  const seen = s.last_seen_at ? new Date(s.last_seen_at).getTime() : 0;
  return Date.now() - seen > 5 * 60_000;
}
