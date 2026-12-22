// Typed API client. Uses cookie-based sessions (credentials: "include"). Never
// stores tokens in localStorage. Surfaces structured API errors.

import type {
  Server,
  ServerSummary,
  SessionInfo,
  Profile,
  AccountSession,
  AuditEntry,
  TelegramState,
  TelegramSettings,
  SetupStatus,
  Resource,
  DomainView,
  SiteCheck,
  InventoryResponse,
  ServiceAuditResponse,
  SecurityAudit,
  ScanState,
  ScanMode,
  Alert,
  AlertInstance,
  EventItem,
  MetricsResponse,
  LogsResponse,
  Topology,
  DetectorResult,
  Page,
  SSHCapabilities,
  SSHOpenRequest,
  SSHSession,
  SSHLogin,
  SSHSetupResult,
  SSHSetupStep,
  Routine,
  RoutineFolder,
  RoutineInput,
  RoutineRun,
  RoutinesState,
  Updates,
  TelegramOperator,
} from "./types";

export class ApiError extends Error {
  code: string;
  requestId: string;
  status: number;
  /** The raw error object, for endpoints that attach context (e.g. the SSH
   *  host-key fingerprint the API actually saw on a mismatch). */
  details: Record<string, unknown>;
  constructor(status: number, code: string, message: string, requestId = "", details: Record<string, unknown> = {}) {
    super(message);
    this.status = status;
    this.code = code;
    this.requestId = requestId;
    this.details = details;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(`/api/v1${path}`, {
    ...init,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
  const text = await resp.text();
  const body = text ? JSON.parse(text) : {};
  if (!resp.ok) {
    const e = body?.error ?? {};
    throw new ApiError(resp.status, e.code ?? "INTERNAL_ERROR", e.message ?? resp.statusText, e.request_id, e);
  }
  return body as T;
}

// sshSessionPath is the base for one live console. The session cookie
// authenticates every call, so no token ever appears in a URL.
function sshSessionPath(serverId: string, sessionId: string): string {
  return `/api/v1/servers/${encodeURIComponent(serverId)}/ssh/sessions/${encodeURIComponent(sessionId)}`;
}

/** WebSocket URL for a live console — the fast path. */
export function sshSocketURL(serverId: string, sessionId: string): string {
  const scheme = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${scheme}//${window.location.host}${sshSessionPath(serverId, sessionId)}/attach`;
}

/**
 * Server-sent-events URL for the same console. Used when a WebSocket is not
 * possible — most often a reverse proxy whose Content-Security-Policy omits
 * `connect-src`, which blocks `wss:` while allowing plain https.
 */
export function sshStreamURL(serverId: string, sessionId: string): string {
  return `${sshSessionPath(serverId, sessionId)}/stream`;
}

/** Where the SSE transport posts keystrokes and window sizes. */
export function sshInputURL(serverId: string, sessionId: string): string {
  return `${sshSessionPath(serverId, sessionId)}/input`;
}

export const api = {
  // auth
  login: (email: string, password: string) =>
    request<SessionInfo>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }),
  logout: () => request<{ status: string }>("/auth/logout", { method: "POST" }),
  session: () => request<SessionInfo>("/auth/session"),
  /** Dashboard settings that follow the account to every device. */
  preferences: () => request<Record<string, unknown>>("/account/preferences"),
  savePreferences: (change: Record<string, unknown>, keepalive = false) =>
    request<{ status: string }>("/account/preferences", { method: "PATCH", body: JSON.stringify(change), keepalive }),
  authProviders: () => request<{ providers: { name: string; start: string }[] }>("/auth/providers"),

  // first-boot provisioning
  setupStatus: () => request<SetupStatus>("/setup/status"),
  completeSetup: (email: string, password: string) =>
    request<SessionInfo>("/setup", { method: "POST", body: JSON.stringify({ email, password }) }),

  // account self-service (Settings → Security)
  updateEmail: (currentPassword: string, email: string) =>
    request<SessionInfo>("/account/email", {
      method: "POST",
      body: JSON.stringify({ current_password: currentPassword, email }),
    }),
  updatePassword: (currentPassword: string, newPassword: string) =>
    request<SessionInfo>("/account/password", {
      method: "POST",
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),

  profile: () => request<Profile>("/account/profile"),
  updateProfile: (name: string) =>
    request<SessionInfo>("/account/profile", { method: "PATCH", body: JSON.stringify({ name }) }),
  /** Returns the provider page to go to; it comes back to Settings. */
  linkIdentity: (provider: string) =>
    request<{ url: string }>(`/account/identities/${encodeURIComponent(provider)}`, { method: "POST" }),
  accountSessions: () => request<Page<AccountSession>>("/account/sessions"),
  /** Pass "others" to sign out every session except this one. */
  revokeSession: (id: string) =>
    request<{ revoked: number }>(`/account/sessions/${encodeURIComponent(id)}`, { method: "DELETE" }),
  auditLog: (limit = 50) => request<Page<AuditEntry>>(`/audit?limit=${limit}`),

  // servers
  servers: () => request<Page<Server>>("/servers"),
  server: (id: string) => request<Server>(`/servers/${id}`),
  summary: (id: string) => request<ServerSummary>(`/servers/${id}/summary`),
  renameServer: (id: string, name: string) =>
    request<Server>(`/servers/${id}`, { method: "PATCH", body: JSON.stringify({ name }) }),
  deleteServer: (id: string) => request<{ status: string }>(`/servers/${id}`, { method: "DELETE" }),

  // discovery-derived
  discovery: (id: string) =>
    request<{ resources: Resource[]; detectors: DetectorResult[]; topology?: Topology }>(`/servers/${id}/discovery`),
  containers: (id: string) => request<Page<Resource>>(`/servers/${id}/containers`),
  services: (id: string) => request<Page<Resource>>(`/servers/${id}/services`),
  databases: (id: string) => request<Page<Resource>>(`/servers/${id}/databases`),
  applications: (id: string) => request<Page<Resource>>(`/servers/${id}/applications`),
  domains: (id: string) => request<Page<DomainView>>(`/servers/${id}/domains`),
  checkDomain: (id: string, fqdn: string, fresh = false) =>
    request<SiteCheck>(`/servers/${id}/domains/${encodeURIComponent(fqdn)}/check${fresh ? "?fresh=1" : ""}`),
  domainImage: (id: string, fqdn: string, kind: "icon" | "cover") =>
    `/api/v1/servers/${id}/domains/${encodeURIComponent(fqdn)}/image?kind=${kind}`,
  inventory: (id: string) => request<InventoryResponse>(`/servers/${id}/inventory`),
  serviceAudit: (id: string) => request<ServiceAuditResponse>(`/servers/${id}/service-audit`),
  security: (id: string) => request<SecurityAudit>(`/servers/${id}/security`),
  startSecurityScan: (id: string, body: { mode?: ScanMode; categories?: string[] }) =>
    request<{ scan_id: string }>(`/servers/${id}/security/scan`, { method: "POST", body: JSON.stringify(body) }),
  securityScan: (id: string, scanId: string) =>
    request<ScanState>(`/servers/${id}/security/scan/${scanId}`),
  topology: (id: string) => request<Topology>(`/servers/${id}/topology`),
  /** `query` may list several metrics (comma-separated); each series is named after its metric. */
  metrics: (id: string, query: string, range: string, signal?: AbortSignal) =>
    request<MetricsResponse>(`/servers/${id}/metrics?query=${encodeURIComponent(query)}&range=${range}`, { signal }),
  logs: (id: string, source?: string, q?: string, range?: string) => {
    const params = new URLSearchParams();
    if (source) params.set("source", source);
    if (q) params.set("q", q);
    if (range) params.set("range", range);
    const qs = params.toString();
    return request<LogsResponse>(`/servers/${id}/logs${qs ? `?${qs}` : ""}`);
  },

  // alerts / events
  alerts: () => request<Page<Alert>>("/alerts"),
  createAlert: (body: Partial<Alert>) => request<Alert>("/alerts", { method: "POST", body: JSON.stringify(body) }),
  // The API rejects unknown fields, so the row's id and org_id are left out.
  updateAlert: ({ id, name, expr, severity, for_seconds, cooldown_seconds, enabled }: Omit<Alert, "org_id">) =>
    request<Alert>(`/alerts/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ name, expr, severity, for_seconds, cooldown_seconds, enabled }),
    }),
  deleteAlert: (id: string) => request<{ status: string }>(`/alerts/${id}`, { method: "DELETE" }),
  alertInstances: () => request<Page<AlertInstance>>("/alerts/instances"),
  telegram: () => request<TelegramState>("/integrations/telegram"),
  startTelegramLink: () => request<TelegramState>("/integrations/telegram/link", { method: "POST" }),
  cancelTelegramLink: () => request<TelegramState>("/integrations/telegram/link", { method: "DELETE" }),
  updateTelegram: (body: TelegramSettings) =>
    request<TelegramState>("/integrations/telegram", { method: "PATCH", body: JSON.stringify(body) }),
  sendTelegram: (kind: "test" | "status") =>
    request<TelegramState>("/integrations/telegram/send", { method: "POST", body: JSON.stringify({ kind }) }),
  disconnectTelegram: () => request<TelegramState>("/integrations/telegram", { method: "DELETE" }),
  events: (limit = 50) => request<Page<EventItem>>(`/events?limit=${limit}`),

  // updates of Pulse itself
  updates: () => request<Updates>("/updates"),
  checkUpdates: () => request<Updates>("/updates/check", { method: "POST" }),
  updateServer: (id: string) => request<RoutineRun>(`/servers/${id}/update`, { method: "POST" }),

  // routines
  routines: (id: string) => request<RoutinesState>(`/servers/${id}/routines`),
  createRoutine: (id: string, body: RoutineInput) =>
    request<Routine>(`/servers/${id}/routines`, { method: "POST", body: JSON.stringify(body) }),
  updateRoutine: (rid: string, body: RoutineInput) =>
    request<Routine>(`/routines/${rid}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteRoutine: (rid: string) => request<{ status: string }>(`/routines/${rid}`, { method: "DELETE" }),
  runRoutine: (rid: string) => request<RoutineRun>(`/routines/${rid}/run`, { method: "POST" }),
  /** Only the output after `offset` of `step`; earlier steps come without any. */
  routineRun: (run: string, step = 0, offset = 0) =>
    request<RoutineRun>(`/routine-runs/${encodeURIComponent(run)}?step=${step}&offset=${offset}`),
  stopRun: (run: string) => request<{ status: string }>(`/routine-runs/${run}/stop`, { method: "POST" }),
  routineFolders: (id: string) => request<{ data: RoutineFolder[] }>(`/servers/${id}/routine-folders`),
  connectRoutines: (id: string, body: Omit<SSHOpenRequest, "cols" | "rows">) =>
    request<{ steps: SSHSetupStep[] }>(`/servers/${id}/routine-access`, { method: "POST", body: JSON.stringify(body) }),
  disconnectRoutines: (id: string) => request<{ key_removed: boolean }>(`/servers/${id}/routine-access`, { method: "DELETE" }),
  telegramOperator: () => request<TelegramOperator>("/account/telegram"),
  inviteTelegramOperator: () => request<TelegramOperator>("/account/telegram", { method: "POST" }),
  unlinkTelegramOperator: () => request<TelegramOperator>("/account/telegram", { method: "DELETE" }),

  // ssh console
  sshCapabilities: () => request<SSHCapabilities>("/ssh/capabilities"),
  openSSHSession: (id: string, body: SSHOpenRequest) =>
    request<SSHSession>(`/servers/${id}/ssh/sessions`, { method: "POST", body: JSON.stringify(body) }),
  setupSSH: (id: string, body: SSHOpenRequest) =>
    request<SSHSetupResult>(`/servers/${id}/ssh/setup`, { method: "POST", body: JSON.stringify(body) }),
  sshLogin: (id: string) => request<{ available: boolean; login: SSHLogin | null }>(`/servers/${id}/ssh/login`),
  saveSSHLogin: (id: string, body: { host: string; port: number; username: string; private_key: string; known_fingerprint?: string }) =>
    request<SSHLogin>(`/servers/${id}/ssh/login`, { method: "PUT", body: JSON.stringify(body) }),
  forgetSSHLogin: (id: string) => request<{ status: string }>(`/servers/${id}/ssh/login`, { method: "DELETE" }),
  /** 404 once the shell is gone; used to decide between resuming and re-dialling. */
  sshSession: (id: string, sid: string) => request<SSHSession>(`/servers/${id}/ssh/sessions/${sid}`),
  closeSSHSession: (id: string, sid: string) =>
    request<{ status: string }>(`/servers/${id}/ssh/sessions/${sid}`, { method: "DELETE" }),

  // enrollment (cloud)
  createEnrollmentToken: () =>
    request<{ enrollment_token: string; expires_at: string }>("/agents/enrollment-tokens", { method: "POST" }),
};
