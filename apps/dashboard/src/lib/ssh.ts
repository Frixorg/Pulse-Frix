import { getPref, setPref } from "@/lib/prefs";
import type { SSHLogin } from "@/api/types";

// What the console remembers about each server. Addresses and host keys follow
// the account, so a new device starts where the last one stopped. Versions
// before that kept them in this browser; those copies still count.

export type AuthMode = "pulse" | "password" | "key";
export interface SSHProfile {
  host: string;
  port: number;
  username: string;
  authMethod: AuthMode;
}

function readLocal<T>(key: string): Record<string, T> {
  try {
    return JSON.parse(localStorage.getItem(key) ?? "{}") as Record<string, T>;
  } catch {
    return {};
  }
}
function dropLocal(key: string, name: string) {
  const all = readLocal<unknown>(key);
  if (!(name in all)) return;
  delete all[name];
  try {
    localStorage.setItem(key, JSON.stringify(all));
  } catch {
    /* storage blocked: nothing was kept there either */
  }
}

export function sshProfile(serverId: string): SSHProfile | undefined {
  return (getPref(`ssh:${serverId}`) as SSHProfile | undefined) ?? readLocal<SSHProfile>("pulse-ssh-profiles")[serverId];
}
/** Without a profile the server is forgotten, on every device. */
export function saveSshProfile(serverId: string, p?: SSHProfile) {
  setPref(`ssh:${serverId}`, p);
  dropLocal("pulse-ssh-profiles", serverId);
}

const pins = () => ({ ...readLocal<string>("pulse-ssh-hostkeys"), ...(getPref("ssh-hostkeys") as Record<string, string> | undefined) });
export const pinnedHostKey = (address: string) => pins()[address] ?? "";
export function pinHostKey(address: string, fingerprint: string) {
  setPref("ssh-hostkeys", { ...pins(), [address]: fingerprint });
  dropLocal("pulse-ssh-hostkeys", address);
}

/** A key kept in this browser only: from an older version, or because the
 *  deployment has no secret to encrypt it with. */
export const localKey = (name: string) => readLocal<string>("pulse-ssh-keys")[name] ?? "";
export const dropLocalKey = (name: string) => dropLocal("pulse-ssh-keys", name);
export function saveLocalKey(name: string, pem: string) {
  try {
    localStorage.setItem("pulse-ssh-keys", JSON.stringify({ ...readLocal<string>("pulse-ssh-keys"), [name]: pem }));
  } catch {
    /* quota or blocked storage: the login has to be typed next time */
  }
}

export const isFor = (l: SSHLogin | null, host: string, port: number, username: string) =>
  !!l && l.host === host.trim() && l.port === (Number(port) || 22) && l.username === username.trim();
