// Typed wrappers over the existing Go API. Every request carries a tab-scoped
// client ID so the backend controller lease can pick one active controller;
// other tabs become read-only. The frontend never builds raw transport
// payloads — only the semantic endpoints below.
import type { NativeBluetoothSnapshot } from "./native-bluetooth-types";
import type { HandyCandidate, HandyConnectionMethod, HandyConnectionPatch, HandyConnectionState } from "./handy-types";
import type { LLMCatalog } from "./catalog-types";
import type { ChatRequestFailure } from "./chat-diagnostic-types";
import type { DiagnosticReportOptions } from "./diagnostic-report-types";
import type { CloudPlanningStatus, ModelConnection, HostedModel } from "./cloud-types";
import { checkedCloudStatus } from "./cloud-status";
import type { ModelCheckReport } from "./model-check-types";
import type { AccessAuditPage } from "./audit-types";
import type { RecoveryCodeStatus, IssuedRecoveryCodes, SessionPolicy } from "./access-types";
import type { RemoteClaim, RemoteCommand, RemoteCommandInput, RemotePresence, RemoteSession, RemoteState } from "./remote-types";
import type {
  AppState,
  AutopilotSettings,
  FreestyleSettings,
  ChatStreamEvent,
  MemoryState,
  MotionStyle,
  HandyModel,
  BluetoothAckPayload,
  BluetoothClientStatus,
  BluetoothCommandsResponse,
  BluetoothStatusResponse,
  BluetoothGatewaySnapshot,
  IntifaceTransportSnapshot,
  ChatMessagesResponse,
  ChatSessionsResponse,
  ConnectionCheckResult,
  CloudDisconnectResponse,
  ControllerTakeoverResponse,
  ControllerSnapshot,
  PromptSetsPayload,
  PatternInput,
  PatternLibrary,
  PatternPreview,
  MotionImportResult,
  LibraryPattern,
  LLMModelImport,
  LLMModelManagerSnapshot,
  ManagedLLMModel,
  LLMProviderStatus,
  ManagedLLMDuplicateSnapshot,
  SetupInstallPlan,
  SetupJob,
  SetupStatus,
  ManagedLlamaRuntimeBuild,
  MediaScanState,
  MediaFunscript,
  MediaMetadataPatch,
  MediaJobState,
  MediaToolStatus,
  MediaSyncEvent,
  MediaSyncStatus,
  MediaPlaybackSettings,
  MediaTagCount,
  MediaVideo,
  OllamaModelInfo,
  OllamaModelScan,
  PatternFeedback,
  SessionArc,
  Persona,
  PersonaDraft,
  PersonaLoreDraft,
  PersonaLorePayload,
  PersonasPayload,
  PromptCompositionPayload,
  PublicSettings,
  UpdateStatus,
  VoiceRequestSnapshot,
  VoiceState,
  VoiceWorkerStatus,
  ElevenLabsAccount,
  ElevenLabsLibraryPage,
  ElevenLabsModel,
  ElevenLabsVoicePage,
  AuthenticationStatus,
  ManagedSessionsResponse,
  UserAccount,
  AccountRole,
  ControlIdentity,
  ControlGrant,
  NetworkConfig,
  NetworkStatus,
  InternetDiscovery,
  CertificatePreparation,
  CommandReceipt,
  AutoblowDevice,
  AutoblowTransportSnapshot,
  CoyoteTransportSnapshot,
  DeviceId,
  DeviceOptionsPatch,
  DeviceOutput,
  HandyInstanceId,
} from "./types";


const CLIENT_ID_KEY = "magichandy-controller-tab-id";
const STOP_SEQUENCE_HEADER = "X-MagicHandy-Stop-Sequence";

type ControllerNavigationType = "navigate" | "reload" | "back_forward" | "prerender" | undefined;

function newControllerClientID(): string {
  try {
    if (typeof globalThis.crypto?.randomUUID === "function") {
      return "ui-" + globalThis.crypto.randomUUID();
    }
  } catch {
    // Math.random remains sufficient for this non-secret, process-local lease ID.
  }
  return "ui-" + Math.random().toString(36).slice(2, 12);
}

function browserNavigationType(): ControllerNavigationType {
  try {
    return (globalThis.performance?.getEntriesByType("navigation")[0] as PerformanceNavigationTiming | undefined)?.type;
  } catch {
    return undefined;
  }
}

function browserSessionStorage(): Pick<Storage, "getItem" | "setItem"> | undefined {
  try {
    return globalThis.window?.sessionStorage;
  } catch {
    return undefined;
  }
}

export function resolveControllerClientID(
  storage: Pick<Storage, "getItem" | "setItem"> | undefined,
  navigationType: ControllerNavigationType,
  generate: () => string = newControllerClientID,
): string {
  let previous = "";
  try {
    previous = storage?.getItem(CLIENT_ID_KEY) ?? "";
  } catch {
    // Storage may be blocked; the in-memory ID still scopes this document.
  }
  if (previous && (navigationType === "reload" || navigationType === "back_forward")) {
    return previous;
  }

  const id = generate();
  try {
    storage?.setItem(CLIENT_ID_KEY, id);
  } catch {
    // The exported in-memory ID remains valid when storage cannot persist it.
  }
  return id;
}

export const clientId = resolveControllerClientID(browserSessionStorage(), browserNavigationType());

export const CLIENT_HEADER = "X-MagicHandy-Client-ID";
export const AUTHENTICATION_REQUIRED_EVENT = "magichandy:authentication-required";
export const COMMAND_RECOVERED_EVENT = "magichandy:command-recovered";
// A phone's command for this tab, forwarded from its motion stream.
export const REMOTE_COMMAND_EVENT = "magichandy:remote-command";
const BACKGROUND_HEADERS = { "X-MagicHandy-Background": "1" };

// Transport metadata copied from backend snapshots. It never grants local
// ownership; the server independently checks session, tab and generation.
let controlGeneration: number | undefined;
let controlEpoch: string | undefined;
let controlRevision: number | undefined;
let controllerResponseOrder = 0;
let requestOrder = 0;
let commandTicket: string | undefined;
let commandSequence = 0;

function controllerRequestHeaders(delivery = true): Record<string, string> {
  return {
    [CLIENT_HEADER]: clientId,
    ...(controlGeneration === undefined ? {} : { "X-MagicHandy-Control-Generation": String(controlGeneration) }),
    ...(controlEpoch === undefined ? {} : { "X-MagicHandy-Control-Epoch": controlEpoch }),
    ...(!delivery || commandTicket === undefined ? {} : {
      "X-MagicHandy-Command-Ticket": commandTicket,
      "X-MagicHandy-Command-ID": newControllerClientID(),
      "X-MagicHandy-Command-Sequence": String(++commandSequence),
    }),
  };
}

function rememberControllerResponse(value: unknown, order: number): void {
  if (!value || typeof value !== "object") return;
  const candidate = "controller" in value ? value.controller : value;
  if (!candidate || typeof candidate !== "object" || !("heartbeat_required" in candidate)) return;
  const epoch = "epoch" in candidate && typeof candidate.epoch === "string" ? candidate.epoch : undefined;
  const revision = "revision" in candidate && typeof candidate.revision === "number" && Number.isSafeInteger(candidate.revision)
    ? candidate.revision : undefined;
  if (epoch === controlEpoch && revision !== undefined && controlRevision !== undefined) {
    if (revision < controlRevision) return;
  } else if (order < controllerResponseOrder) return;
  const generation = candidate.heartbeat_required === true && "generation" in candidate &&
    typeof candidate.generation === "number" && Number.isSafeInteger(candidate.generation)
    ? candidate.generation : undefined;
  const scopeChanged = epoch !== controlEpoch || generation !== controlGeneration;
  if (epoch === controlEpoch && generation !== undefined && controlGeneration !== undefined && generation < controlGeneration) return;
  controllerResponseOrder = Math.max(order, controllerResponseOrder);
  controlRevision = revision;
  controlGeneration = epoch === controlEpoch && generation !== undefined && controlGeneration !== undefined
    ? Math.max(generation, controlGeneration) : generation;
  controlEpoch = generation === undefined ? undefined : epoch;
  commandTicket = generation !== undefined && "command_ticket" in candidate && typeof candidate.command_ticket === "string"
    ? candidate.command_ticket : undefined;
  if (scopeChanged) commandSequence = 0;
  if ("command_sequence" in candidate && typeof candidate.command_sequence === "number" && Number.isSafeInteger(candidate.command_sequence)) {
    commandSequence = Math.max(commandSequence, candidate.command_sequence);
  }
}

export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  signal?: AbortSignal,
  extraHeaders?: Record<string, string>,
  keepalive = false,
): Promise<T> {
  const order = ++requestOrder;
  const delivery = method !== "GET" && method !== "HEAD" && !stopDeliveryPath(path) &&
    path !== "/api/chat/cursor" && path !== "/api/notice-preferences" &&
    !/^\/api\/transport\/bluetooth\/(?:status|ack)$/.test(path) &&
    !(path === "/api/transport/bluetooth/disconnect" && extraHeaders?.["X-MagicHandy-Gateway-Generation"]) &&
    !/^\/api\/(?:auth|accounts|network|controller|remote)(?:\/|$)/.test(path);
  const headers: Record<string, string> = { Accept: "application/json", ...controllerRequestHeaders(delivery), ...extraHeaders };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  let res: Response;
  let text: string;
  try {
    res = await fetch(path, {
      method, headers, body: body === undefined ? undefined : JSON.stringify(body), signal, keepalive,
    });
    text = await res.text();
    if (signal?.aborted) throw new DOMException("Request aborted", "AbortError");
  } catch (reason) {
    if (headers["X-MagicHandy-Command-ID"] && method !== "GET" && method !== "HEAD" && !signal?.aborted && !stopDeliveryPath(path)) {
      return recoverCommandResponse<T>(headers["X-MagicHandy-Command-ID"]);
    }
    throw reason;
  }
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith("/api/auth/")) {
      controlGeneration = undefined;
      controlEpoch = undefined;
      controlRevision = undefined;
      commandTicket = undefined;
      window.dispatchEvent(new Event(AUTHENTICATION_REQUIRED_EVENT));
    }
    let message = `Request failed (${res.status})`;
    if (parsed && typeof parsed === "object" && "error" in parsed) {
      message = String((parsed as { error: unknown }).error);
    }
    throw new ApiError(message, res.status, parsed);
  }
  rememberControllerResponse(parsed, order);
  return parsed as T;
}

function stopDeliveryPath(path: string): boolean {
  return ["/api/motion/stop", "/api/transport/cloud/stop", "/api/transport/bluetooth/stop"].includes(path);
}

async function recoverCommandResponse<T>(id: string): Promise<T> {
  const abort = new AbortController();
  const timeout = window.setTimeout(() => abort.abort(), 3000);
  try {
    const response = await fetch(`/api/controller/commands/${encodeURIComponent(id)}`, {
      method: "GET", headers: { Accept: "application/json", [CLIENT_HEADER]: clientId }, signal: abort.signal,
    });
    if (!response.ok) throw new Error("No retained command receipt");
    const receipt = JSON.parse(await response.text()) as CommandReceipt;
    if (receipt.state !== "complete" || !receipt.replayable || !receipt.http_status) {
      throw new Error("The original request has no replayable result");
    }
    window.dispatchEvent(new Event(COMMAND_RECOVERED_EVENT));
    if (receipt.http_status < 200 || receipt.http_status >= 300) {
      const payload = receipt.response;
      const message = payload && typeof payload === "object" && "error" in payload ? String(payload.error) : `Request failed (${receipt.http_status})`;
      throw new ApiError(message, receipt.http_status, payload);
    }
    return (receipt.response ?? null) as T;
  } catch (reason) {
    if (reason instanceof ApiError) throw reason;
    // A query is safe after response loss. Re-sending the mutation with a new
    // ID would turn an unknown outcome into possible duplicate execution.
    throw new ApiError("The command outcome is unconfirmed. Check the current state or use Stop before trying again.", 0, { command_id: id });
  } finally {
    window.clearTimeout(timeout);
  }
}

async function uploadVoiceTranscription(audio: Blob, format: string, stopSequence?: number, signal?: AbortSignal): Promise<{ request: VoiceRequestSnapshot }> {
  const headers: Record<string, string> = {
    Accept: "application/json",
    "Content-Type": `audio/${format}`,
    ...controllerRequestHeaders(),
  };
  if (stopSequence !== undefined) headers["X-MagicHandy-Stop-Sequence"] = String(stopSequence);
  const res = await fetch("/api/voice/transcriptions", {
    method: "POST",
    headers,
    body: audio,
    signal,
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    if (res.status === 401) window.dispatchEvent(new Event(AUTHENTICATION_REQUIRED_EVENT));
    const message = parsed && typeof parsed === "object" && "error" in parsed
      ? String((parsed as { error: unknown }).error)
      : `Transcription upload failed (${res.status})`;
    throw new ApiError(message, res.status, parsed);
  }
  return parsed as { request: VoiceRequestSnapshot };
}

// uploadThumbnail posts a captured frame as raw bytes. The shared request()
// helper JSON-encodes its body, which a JPEG cannot survive.
async function uploadThumbnail(id: string, image: Blob): Promise<{ status: string }> {
  const res = await fetch(`/api/media/videos/${encodeURIComponent(id)}/thumbnail`, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "image/jpeg", ...controllerRequestHeaders() },
    body: image,
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    const message = parsed && typeof parsed === "object" && "error" in parsed
      ? String((parsed as { error: unknown }).error)
      : `Thumbnail upload failed (${res.status})`;
    throw new ApiError(message, res.status, parsed);
  }
  return parsed as { status: string };
}

// uploadPortrait posts a persona portrait as raw bytes, for the same reason
// uploadThumbnail exists: request() JSON-encodes its body, which a JPEG cannot
// survive. The browser has already downscaled it on the canvas path.
async function uploadPortrait(id: string, image: Blob): Promise<PersonasPayload> {
  const res = await fetch(`/api/personas/${encodeURIComponent(id)}/portrait`, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "image/jpeg", ...controllerRequestHeaders() },
    body: image,
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    const message = parsed && typeof parsed === "object" && "error" in parsed
      ? String((parsed as { error: unknown }).error)
      : `Portrait upload failed (${res.status})`;
    throw new ApiError(message, res.status, parsed);
  }
  return parsed as PersonasPayload;
}

async function uploadAccountProfileImage(image: Blob): Promise<{ account: UserAccount }> {
  const path = "/api/auth/profile-image";
  const res = await fetch(path, {
    method: "PUT",
    headers: { Accept: "application/json", "Content-Type": "image/jpeg", ...controllerRequestHeaders() },
    body: image,
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    if (res.status === 401) window.dispatchEvent(new Event(AUTHENTICATION_REQUIRED_EVENT));
    const message = parsed && typeof parsed === "object" && "error" in parsed
      ? String((parsed as { error: unknown }).error)
      : `Profile image upload failed (${res.status})`;
    throw new ApiError(message, res.status, parsed);
  }
  return parsed as { account: UserAccount };
}

async function uploadPersonaArchive(file: File): Promise<PersonasPayload> {
  const res = await fetch("/api/personas/import", {
    method: "POST",
    headers: {
      Accept: "application/json",
      "Content-Type": "application/vnd.magichandy.persona+zip",
      ...controllerRequestHeaders(),
    },
    body: file,
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    const message = parsed && typeof parsed === "object" && "error" in parsed
      ? String((parsed as { error: unknown }).error)
      : `Persona import failed (${res.status})`;
    throw new ApiError(message, res.status, parsed);
  }
  return parsed as PersonasPayload;
}

// A partial persona response indicates an incompatible or damaged core. Enum
// vocabularies and bounds are behavior, not decoration, so the browser must not
// fabricate values that the backend may reject.
function normalizePersonas(payload: PersonasPayload): PersonasPayload {
  const stringList = (value: unknown) =>
    Array.isArray(value) && value.length > 0 && value.every((item) => typeof item === "string");
  const positiveInteger = (value: unknown) =>
    typeof value === "number" && Number.isInteger(value) && value > 0;
  const personaRecord = (value: unknown): value is Persona => {
    if (!value || typeof value !== "object") return false;
    const item = value as Record<string, unknown>;
    return typeof item.id === "string"
      && typeof item.name === "string"
      && typeof item.description === "string"
      && typeof item.chat_voice === "string"
      && (item.reply_length === undefined || typeof item.reply_length === "string")
      && typeof item.reaction_style === "string"
      && typeof item.prompt_set_id === "string"
      && typeof item.default_focus_area === "string"
      && typeof item.lore_mode === "string"
      && typeof item.lore_count === "number"
      && typeof item.has_portrait === "boolean"
      && typeof item.created_at === "string"
      && typeof item.updated_at === "string";
  };
  const promptSetRecord = (value: unknown) => {
    if (!value || typeof value !== "object") return false;
    const item = value as Record<string, unknown>;
    return typeof item.id === "string"
      && typeof item.name === "string"
      && typeof item.system === "string"
      && typeof item.builtin === "boolean";
  };
  const options = payload?.options;
  const complete = Array.isArray(payload?.personas) && payload.personas.every(personaRecord)
    && Array.isArray(payload?.prompt_sets) && payload.prompt_sets.every(promptSetRecord)
    && (payload?.persona === undefined || personaRecord(payload.persona))
    && typeof payload?.active_persona_id === "string"
    && typeof payload?.active_session_id === "string"
    && typeof payload?.default_persona?.name === "string"
    && typeof payload?.default_persona?.description === "string"
    && typeof payload?.default_persona?.chat_voice === "string"
    && typeof payload?.default_persona?.prompt_set_id === "string"
    && stringList(options?.chat_voices)
    && stringList(options?.reaction_styles)
    && stringList(options?.focus_areas)
    && stringList(options?.lore_modes)
    && positiveInteger(options?.max_name)
    && positiveInteger(options?.max_description)
    && positiveInteger(options?.max_portrait_edge)
    && positiveInteger(options?.max_lore_entries)
    && positiveInteger(options?.max_lore_text)
    && positiveInteger(options?.max_lore_total)
    && positiveInteger(options?.max_lore_keywords)
    && positiveInteger(options?.max_lore_keyword);
  if (!complete) {
    throw new ApiError(
      "Persona response is incomplete; restart or update the MagicHandy core.",
      502,
      payload,
    );
  }
  return payload;
}

export class ApiError extends Error {
  constructor(message: string, readonly status: number, readonly body: unknown) {
    super(message);
  }
}

export const api = {
  sessionPolicy: (signal?: AbortSignal) => request<SessionPolicy>("GET", "/api/auth/session-policy", undefined, signal),
  saveSessionPolicy: (idleMinutes: number, signal?: AbortSignal) => request<SessionPolicy>("PUT", "/api/auth/session-policy", { idle_minutes: idleMinutes }, signal),
  noticePreferences: (scope: "account" | "browser", signal?: AbortSignal) => request<import("../notice-catalog").NoticePreferences>("GET", "/api/notice-preferences", undefined, signal, { "X-MagicHandy-Notice-Scope": scope }),
  saveNoticePreference: (id: string, hidden: boolean, scope: "account" | "browser", signal?: AbortSignal) => request<import("../notice-catalog").NoticePreferences>("PUT", "/api/notice-preferences", { notice_id: id, hidden }, signal, { "X-MagicHandy-Notice-Scope": scope }),
  resetNoticePreferences: (scope: "account" | "browser", signal?: AbortSignal) => request<import("../notice-catalog").NoticePreferences>("DELETE", "/api/notice-preferences", undefined, signal, { "X-MagicHandy-Notice-Scope": scope }),
  accessAudit: (before = 0, signal?: AbortSignal) => request<AccessAuditPage>("GET", `/api/audit?before=${before}`, undefined, signal),
  exportAccessAudit: (before: number, signal?: AbortSignal) => request<AccessAuditPage>("GET", `/api/audit/export?before=${before}`, undefined, signal),
  // Authentication. The HttpOnly session token never enters React; these
  // methods only exchange credentials for backend-owned cookie state.
  authStatus: (signal?: AbortSignal) =>
    request<AuthenticationStatus>("GET", "/api/auth/status", undefined, signal),
  authLogin: (username: string, password: string) =>
    request<{ account: UserAccount; expires_at: string }>("POST", "/api/auth/login", { username, password }),
  authBootstrap: (username: string, password: string) =>
    request<{ account: UserAccount }>("POST", "/api/auth/bootstrap", { username, password }),
  authLogout: () => request<null>("POST", "/api/auth/logout", {}),
  recoveryCodeStatus: (signal?: AbortSignal) => request<RecoveryCodeStatus>("GET", "/api/auth/recovery-codes", undefined, signal),
  replaceRecoveryCodes: (password: string, signal?: AbortSignal) => request<IssuedRecoveryCodes>("POST", "/api/auth/recovery-codes", { password }, signal),
  removeRecoveryCodes: (password: string, signal?: AbortSignal) => request<RecoveryCodeStatus>("DELETE", "/api/auth/recovery-codes", { password }, signal),
  recoverPassword: (username: string, code: string, password: string, signal?: AbortSignal) => request<{ recovered: boolean }>("POST", "/api/auth/recover", { username, code, password }, signal),
  authSessions: (signal?: AbortSignal) => request<ManagedSessionsResponse>("GET", "/api/auth/sessions", undefined, signal),
  renameSession: (id: string, name: string, signal?: AbortSignal) => request<{ updated: boolean }>("PATCH", `/api/auth/sessions/${encodeURIComponent(id)}`, { name }, signal),
  revokeSession: (id: string, signal?: AbortSignal) => request<{ revoked: number; current_revoked: boolean }>("DELETE", `/api/auth/sessions/${encodeURIComponent(id)}`, undefined, signal),
  revokeOtherSessions: (signal?: AbortSignal) => request<{ revoked: number; current_revoked: boolean }>("DELETE", "/api/auth/sessions", undefined, signal),
  authChangePassword: (currentPassword: string, newPassword: string) =>
    request<null>("PUT", "/api/auth/password", { current_password: currentPassword, new_password: newPassword }),
  accounts: (signal?: AbortSignal) => request<{ accounts: UserAccount[] }>("GET", "/api/accounts", undefined, signal),
  controlGrant: (id: string, signal?: AbortSignal) => request<{ grant: ControlGrant | null }>("GET", `/api/accounts/${encodeURIComponent(id)}/control-grant`, undefined, signal),
  grantControl: (id: string, duration: number | "permanent") => request<{ grant: ControlGrant }>("PUT", `/api/accounts/${encodeURIComponent(id)}/control-grant`, duration === "permanent" ? { permanent: true } : { duration_minutes: duration }),
  revokeControl: (id: string) => request<{ grant: null }>("DELETE", `/api/accounts/${encodeURIComponent(id)}/control-grant`),
  networkStatus: (signal?: AbortSignal) => request<NetworkStatus>("GET", "/api/network", undefined, signal),
  discoverInternet: (signal?: AbortSignal) => request<InternetDiscovery>("POST", "/api/network/discover", {}, signal),
  prepareNetworkCertificate: (config: NetworkConfig, password: string, signal?: AbortSignal) => request<CertificatePreparation>("POST", "/api/network/certificate", { config, password }, signal),
  certificatePreparation: (signal?: AbortSignal) => request<CertificatePreparation>("GET", "/api/network/certificate", undefined, signal),
  validateNetwork: (config: NetworkConfig) => request<{ valid: boolean; config: NetworkConfig; message: string }>("POST", "/api/network/validate", { config }),
  saveNetwork: (config: NetworkConfig, password: string) => request<{ restart_required: boolean }>("PUT", "/api/network", { config, password }),
  networkReport: () => request<Record<string, unknown>>("GET", "/api/network/report"),
  createAccount: (username: string, password: string, role: AccountRole, interface_access: "full" | "remote" = "full") =>
    request<{ account: UserAccount }>("POST", "/api/accounts", { username, password, role, interface_access }),
  resetAccountPassword: (id: string, password: string) =>
    request<null>("PUT", `/api/accounts/${encodeURIComponent(id)}/password`, { password }),
  setAccountInterfaceAccess: (id: string, interface_access: "full" | "remote") => request("PUT", `/api/accounts/${encodeURIComponent(id)}/interface-access`, { interface_access }),
  setAccountDisabled: (id: string, disabled: boolean) =>
    request<null>("PUT", `/api/accounts/${encodeURIComponent(id)}/disabled`, { disabled }),
  controlIdentities: () =>
    request<{ control_identities: ControlIdentity[] }>("GET", "/api/auth/control-identities"),
  selectControlIdentity: (accountID: string) =>
    request<{ control_identities: ControlIdentity[] }>("PUT", "/api/auth/control-identity", { account_id: accountID }),
  accountProfileImageURL: (account: UserAccount) => account.has_profile_image
    ? `/api/accounts/${encodeURIComponent(account.id)}/profile-image?v=${encodeURIComponent(account.profile_updated_at ?? "")}`
    : "",
  saveAccountProfileImage: (image: Blob) => uploadAccountProfileImage(image),
  deleteAccountProfileImage: () => request<{ account: UserAccount }>("DELETE", "/api/auth/profile-image"),

  // A hidden tab observes in the background: it never renews its lease (ADR 0056).
  getState: (signal?: AbortSignal, background = false) =>
    request<AppState>("GET", "/api/state", undefined, signal, background ? BACKGROUND_HEADERS : undefined),
  controllerState: (signal?: AbortSignal, background = false) =>
    request<ControllerSnapshot>("GET", "/api/controller", undefined, signal, background ? BACKGROUND_HEADERS : undefined),
  takeControl: () => request<ControllerTakeoverResponse>("POST", "/api/controller/takeover", {}),
  controllerHeartbeat: (signal?: AbortSignal, background = false) =>
    request<ControllerSnapshot>("POST", "/api/controller/heartbeat", {}, signal, background ? BACKGROUND_HEADERS : undefined),
  commandReceipt: (id: string, signal?: AbortSignal) => request<CommandReceipt>("GET", `/api/controller/commands/${encodeURIComponent(id)}`, undefined, signal),

  // Motion — semantic commands only.
  stopMotion: () => request<{ error?: string; stop_status?: "confirmed" | "pending" | "unconfirmed" | "no_device"; transport_stop_confirmed?: boolean }>("POST", "/api/motion/stop", {}),
  // Manual test target uses semantic pattern and speed fields.
  startManualTest: (body: { pattern: string; speed_percent: number }) =>
    request("POST", "/api/motion/start", body),
  followVibration: () => request("POST", "/api/motion/vibration/follow", {}),
  setTempo: (tempo: import("./tempo-types").TempoSpec, stopSequence: number) => request<import("./types").MotionInfo>("POST", "/api/motion/tempo", { tempo }, undefined, { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  tempoRoutines: () => request<{ routines: import("./tempo-types").TempoRoutine[] }>("GET", "/api/motion/tempo/routines"),
  pauseMotion: () => request("POST", "/api/motion/pause", {}),
  resumeMotion: () => request("POST", "/api/motion/resume", {}),
  resetMotionPosition: (failureID: string) => request<import("./types").MotionInfo>("POST", "/api/motion/reset-position", { failure_id: failureID }),
  activateEdge: () => request("POST", "/api/motion/edge", {}),
  holdStill: () => request("POST", "/api/motion/edge?style=still", {}),
  resumeStillHold: () => request("POST", "/api/motion/edge/resume?style=still", {}),
  resumeEdge: (id?: string) => request("POST", "/api/motion/edge/resume" + (id ? "?hold_id=" + encodeURIComponent(id) : ""), {}),
  adjustEdge: (action: "gentler" | "faster" | "stay", id: string) =>
    request("POST", (action === "stay" ? "/api/motion/edge?" : "/api/motion/edge/pace?") + new URLSearchParams({ action, hold_id: id }), {}),
  nextEdgeNote: (sessionID: string, signal?: AbortSignal) =>
    request<{ note: import("./edge-types").NextEdgeNote | null }>("GET", "/api/chat/edge-note?session_id=" + encodeURIComponent(sessionID), undefined, signal),
  clearEdgeNote: (sessionID: string, seq: number, remoteSequence?: number) => {
    const path = remoteSequence === undefined ? "/api/chat/edge-note" : "/api/remote/chat/edge-note";
    const headers = remoteSequence === undefined ? undefined : { [STOP_SEQUENCE_HEADER]: String(remoteSequence) };
    return request("DELETE", path + "?" + new URLSearchParams({ session_id: sessionID, note_seq: String(seq) }), undefined, undefined, headers);
  },
  applyQuick: (patch: Partial<{
    speed_min_percent: number;
    speed_max_percent: number;
    stroke_min_percent: number;
    stroke_max_percent: number;
    reverse_direction: boolean;
    style: MotionStyle | string;
    handy_model: HandyModel | string;
  }>) => request("POST", "/api/motion/quick", patch),

  // Shared-engine modes. Freestyle is surfaced in Preset Modes; Autopilot is
  // surfaced with its conversation in Chat.
  getModes: () => request("GET", "/api/modes"),
  startMode: (mode: string, options?: Record<string, unknown>) =>
    request("POST", "/api/modes/start", { mode, ...(options ?? {}) }),
  stopMode: () => request("POST", "/api/modes/stop", {}),

  // Pattern library. Point arrays and previews are loaded only in this route;
  // the regular state poll carries counts, not content documents.
  getLibrary: (signal?: AbortSignal) => request<{ library: PatternLibrary }>("GET", "/api/library", undefined, signal),
  previewPattern: (body: PatternInput, signal?: AbortSignal) => request<{ preview: PatternPreview }>("POST", "/api/library/preview", body, signal),
  createPattern: (body: PatternInput) => request<{ pattern: LibraryPattern }>("POST", "/api/library/patterns", body),
  patchPattern: (id: string, patch: Partial<LibraryPattern>) =>
    request<{ pattern: LibraryPattern }>("PATCH", `/api/library/patterns/${encodeURIComponent(id)}`, patch),
  deletePattern: (id: string) => request("DELETE", `/api/library/patterns/${encodeURIComponent(id)}`),
  playPattern: (id: string, speedPercent: number, feel = "original") =>
    request("POST", `/api/library/patterns/${encodeURIComponent(id)}/play`, { speed_percent: speedPercent, feel }),
  deleteProgram: (id: string) => request("DELETE", `/api/library/programs/${encodeURIComponent(id)}`),
  playProgram: (id: string, speedPercent: number) =>
    request("POST", `/api/library/programs/${encodeURIComponent(id)}/play`, { speed_percent: speedPercent }),
  patternFeedback: (pattern_id: string, rating: -1 | 1) =>
    request<{ feedback: PatternFeedback; pattern: LibraryPattern }>("POST", "/api/library/feedback", { pattern_id, rating }),
  undoPatternFeedback: (id: number) =>
    request<{ feedback: PatternFeedback; pattern: LibraryPattern }>("POST", `/api/library/feedback/${id}/undo`),
  setPatternAutoDisable: (enabled: boolean) =>
    request<{ auto_disable: boolean }>("PUT", "/api/library/auto-disable", { enabled }),
  importMotionContent: (file: File, asKind: "pattern" | "program") => importMotionContent(file, asKind),
  exportPattern: (id: string) => download(`/api/library/patterns/${encodeURIComponent(id)}/export`),
  exportProgram: (id: string) => download(`/api/library/programs/${encodeURIComponent(id)}/export`),

  // Local video catalog. Streaming takes opaque catalog IDs and stays
  // read-only; scans and metadata backfill require the active controller.
  mediaVideos: (signal?: AbortSignal) => request<{ videos: MediaVideo[] }>("GET", "/api/media/videos", undefined, signal),
  mediaScan: (signal?: AbortSignal) => request<{ scan: MediaScanState }>("GET", "/api/media/scan", undefined, signal),
  startMediaScan: () => request<{ scan: MediaScanState }>("POST", "/api/media/scan", {}),
  cancelMediaScan: () => request<{ scan: MediaScanState }>("DELETE", "/api/media/scan"),
  saveMediaDuration: (id: string, duration_ms: number) =>
    request<{ status: string }>("POST", "/api/media/duration", { id, duration_ms }),
  mediaStreamURL: (id: string) => `/api/media/videos/${encodeURIComponent(id)}/stream`,
  mediaFunscript: (id: string, signal?: AbortSignal) =>
    request<{ funscript: MediaFunscript }>("GET", `/api/media/videos/${encodeURIComponent(id)}/funscript`, undefined, signal),
  saveMediaScriptOffset: (id: string, scriptOffsetMillis: number) =>
    request("POST", "/api/media/script-offset", { id, script_offset_ms: scriptOffsetMillis }),
  saveMediaMetadata: (id: string, patch: MediaMetadataPatch) =>
    request<{ video: MediaVideo }>("PATCH", `/api/media/videos/${encodeURIComponent(id)}/metadata`, patch),
  tagMediaVideos: (ids: string[], add: string[], remove: string[]) =>
    request<{ videos: MediaVideo[] }>("POST", "/api/media/videos/tags", { ids, add, remove }),
  renameMediaTag: (from: string, to: string) =>
    request<{ renamed: number; tags: MediaTagCount[] }>("POST", "/api/media/tags/rename", { from, to }),
  deleteMediaTag: (tag: string) =>
    request<{ removed: number; tags: MediaTagCount[] }>("POST", "/api/media/tags/delete", { tag }),
  reportRemotePresence: (presence: RemotePresence, signal?: AbortSignal) =>
    request<{ remote: RemoteState }>("POST", "/api/remote/presence", presence, signal),
  withdrawRemotePresence: () => request<{ status: string }>("DELETE", "/api/remote/presence", undefined, undefined, undefined, true),
  remoteVideos: (query: string, offset = 0, signal?: AbortSignal) => request<{ videos: import("./remote-types").RemoteVideoItem[]; has_more: boolean; next_offset: number }>("GET", `/api/remote/videos?q=${encodeURIComponent(query)}&offset=${offset}`, undefined, signal),
  remoteMessages: (sessionID: string, signal?: AbortSignal) => request<{ messages: import("./remote-types").RemoteDisplayMessage[]; next_edge_note?: import("./edge-types").NextEdgeNote|null }>("GET", `/api/remote/chat/messages?session_id=${encodeURIComponent(sessionID)}`, undefined, signal),
  remoteState: (signal?: AbortSignal) => request<{ remote: RemoteState }>("GET", "/api/remote/state", undefined, signal),
  sendRemoteCommand: (command: RemoteCommandInput, stopSequence: number) =>
    request<{ command: RemoteCommand }>("POST", "/api/remote/commands", command, undefined, { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  claimRemoteCommand: (id: string, stopSequence: number) =>
    request<RemoteClaim>("POST", `/api/remote/commands/${encodeURIComponent(id)}/claim`, {}, undefined, { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  remoteEventsURL: () => `/api/remote/events?client_id=${encodeURIComponent(clientId)}`,
  remoteKeepalive: (signal?: AbortSignal) =>
    request<{ keepalive: { renewed: boolean; lease_expires_in_ms?: number } }>("POST", "/api/remote/keepalive", {}, signal),
  remoteEdge: (stopSequence: number, still = false) =>
    request<{ session: RemoteSession }>("POST", still ? "/api/remote/edge?style=still" : "/api/remote/edge", {}, undefined, { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  remoteEdgeResume: (stopSequence: number, still = false, id?: string) => {
    const query = new URLSearchParams();
    if (still) query.set("style", "still");
    if (id) query.set("hold_id", id);
    const path = "/api/remote/edge/resume" + (query.size ? "?" + query : "");
    return request<{ session: RemoteSession }>("POST", path, {}, undefined, { [STOP_SEQUENCE_HEADER]: String(stopSequence) });
  },
  remoteAdjustEdge: (sequence: number, action: "gentler" | "faster" | "stay", id: string) =>
    request("POST", (action === "stay" ? "/api/remote/edge?" : "/api/remote/edge/pace?") + new URLSearchParams({ action, hold_id: id }), {}, undefined, { [STOP_SEQUENCE_HEADER]: String(sequence) }),
  saveMediaPlayback: (patch: Partial<{
    script_smoothing_percent: number;
    peak_rounding_ms: number;
    apply_video_speed_limit: boolean;
  }>) => request<MediaPlaybackSettings>("POST", "/api/media/playback", patch),

  // Session buildup is the user's as much as the model's: progress you can
  // see but not move would be a readout, not an override.
  setAutopilotArc: (percent: number) =>
    request<{ session_arc: SessionArc }>("PUT", "/api/modes/autopilot/arc", { percent }),
  resetAutopilotArc: () =>
    request<{ session_arc: SessionArc }>("PUT", "/api/modes/autopilot/arc", { reset: true }),

  // Personas — named presets over the personalization axes, plus a portrait.
  // Selecting one writes the chat session, never the settings document.
  personas: (signal?: AbortSignal) =>
    request<PersonasPayload>("GET", "/api/personas", undefined, signal).then(normalizePersonas),
  createPersona: (draft: PersonaDraft) =>
    request<PersonasPayload>("POST", "/api/personas", draft).then(normalizePersonas),
  importPersona: (file: File) => uploadPersonaArchive(file).then(normalizePersonas),
  updatePersona: (id: string, draft: PersonaDraft) =>
    request<PersonasPayload>("PATCH", `/api/personas/${encodeURIComponent(id)}`, draft).then(normalizePersonas),
  deletePersona: (id: string) =>
    request<PersonasPayload>("DELETE", `/api/personas/${encodeURIComponent(id)}`).then(normalizePersonas),
  duplicatePersona: (id: string) =>
    request<PersonasPayload>("POST", `/api/personas/${encodeURIComponent(id)}/duplicate`, {}).then(normalizePersonas),
  exportPersona: (id: string) =>
    download(`/api/personas/${encodeURIComponent(id)}/export`, "persona.mhpersona"),
  savePersonaPortrait: (id: string, image: Blob) => uploadPortrait(id, image).then(normalizePersonas),
  deletePersonaPortrait: (id: string) =>
    request<PersonasPayload>("DELETE", `/api/personas/${encodeURIComponent(id)}/portrait`).then(normalizePersonas),
  // Empty clears the binding back to the global axis values.
  selectSessionPersona: (sessionID: string, personaID: string) =>
    request<PersonasPayload>("PUT", `/api/chat/sessions/${encodeURIComponent(sessionID)}/persona`,
      { persona_id: personaID }).then(normalizePersonas),
  personaPortraitURL: (item: Persona) =>
    item.has_portrait
      ? `/api/personas/${encodeURIComponent(item.id)}/portrait?v=${encodeURIComponent(item.portrait_updated_at ?? "")}`
      : "",
  personaLore: (id: string, signal?: AbortSignal) =>
    request<PersonaLorePayload>("GET", `/api/personas/${encodeURIComponent(id)}/lore`, undefined, signal),
  createPersonaLore: (id: string, draft: PersonaLoreDraft) =>
    request<PersonaLorePayload>("POST", `/api/personas/${encodeURIComponent(id)}/lore`, draft),
  updatePersonaLore: (id: string, loreID: string, draft: PersonaLoreDraft) =>
    request<PersonaLorePayload>(
      "PATCH",
      `/api/personas/${encodeURIComponent(id)}/lore/${encodeURIComponent(loreID)}`,
      draft,
    ),
  deletePersonaLore: (id: string, loreID: string) =>
    request<PersonaLorePayload>(
      "DELETE",
      `/api/personas/${encodeURIComponent(id)}/lore/${encodeURIComponent(loreID)}`,
    ),

  // Media tooling. Thumbnails and conversion both need the optional external
  // FFmpeg; the compatibility report does not, because the browser produced it.
  mediaThumbnailURL: (video: MediaVideo) =>
    video.thumbnail_generated_at
      ? `/api/media/videos/${encodeURIComponent(video.id)}/thumbnail?v=${encodeURIComponent(video.thumbnail_generated_at)}`
      : "",
  saveMediaThumbnail: uploadThumbnail,
  // Reports what the browser actually did with a file. This is the only signal
  // that catches a supported container holding a codec this browser lacks.
  reportMediaCompatibility: (id: string, compatibility: "playable" | "unsupported_codec") =>
    request<{ status: string }>("POST", "/api/media/compatibility", { id, compatibility }),
  mediaTools: (signal?: AbortSignal) =>
    request<{ tools: MediaToolStatus }>("GET", "/api/media/tools", undefined, signal),
  mediaJob: (signal?: AbortSignal) => request<{ job: MediaJobState }>("GET", "/api/media/job", undefined, signal),
  cancelMediaJob: () => request<{ job: MediaJobState }>("DELETE", "/api/media/job"),
  generateMediaThumbnails: (redo = false) =>
    request<{ job: MediaJobState }>("POST", "/api/media/thumbnails", { redo }),
  clearMediaThumbnails: () => request<{ removed: number }>("DELETE", "/api/media/thumbnails"),
  convertMedia: (ids: string[] = []) => request<{ job: MediaJobState }>("POST", "/api/media/convert", { ids }),

  mediaSync: (event: MediaSyncEvent, stopSequence?: number, signal?: AbortSignal, keepalive = false) =>
    request<{ sync: MediaSyncStatus }>(
      "POST",
      "/api/media/sync",
      event,
      signal,
      stopSequence === undefined ? undefined : { [STOP_SEQUENCE_HEADER]: String(stopSequence) },
      keepalive,
    ),

  // Memory.
  getMemory: () => request<MemoryState>("GET", "/api/memory"),
  addMemory: (text: string) => request<MemoryState>("POST", "/api/memory", { text }),
  setMemoryEnabled: (enabled: boolean) => request("POST", "/api/memory/enabled", { enabled }),
  setMemoryItemEnabled: (id: string, enabled: boolean) =>
    request("PATCH", `/api/memory/${encodeURIComponent(id)}`, { enabled }),
  removeMemory: (id: string) => request("DELETE", `/api/memory/${encodeURIComponent(id)}`),
  clearMemory: () => request("POST", "/api/memory/clear", {}),

  promptComposition: (signal?: AbortSignal) =>
    request<PromptCompositionPayload>(
      "GET",
      "/api/diagnostics/prompt-composition",
      undefined,
      signal,
    ),

  chatFailures: (sessionID: string, signal?: AbortSignal) =>
    request<{ failures: ChatRequestFailure[] }>("GET", `/api/diagnostics/chat-failures?session_id=${encodeURIComponent(sessionID)}`, undefined, signal),
  productionChatTest: (message: string, signal?: AbortSignal) =>
    request<{ valid: boolean; report: ChatRequestFailure }>("POST", "/api/diagnostics/chat-test", { message }, signal),
  chatFailure: (sessionID: string, id: number, includeContent: boolean, signal?: AbortSignal) =>
    request<ChatRequestFailure>("GET", `/api/diagnostics/chat-failures/${id}?session_id=${encodeURIComponent(sessionID)}&include_content=${includeContent}`, undefined, signal),

  // Prompt sets.
  getPromptSets: () => request<PromptSetsPayload>("GET", "/api/prompt-sets"),
  createPromptSet: (name: string, system: string) =>
    request<PromptSetsPayload>("POST", "/api/prompt-sets", { name, system }),
  updatePromptSet: (id: string, name: string, system: string) =>
    request<PromptSetsPayload>("PUT", `/api/prompt-sets/${encodeURIComponent(id)}`, { name, system }),
  deletePromptSet: (id: string) => request<PromptSetsPayload>("DELETE", `/api/prompt-sets/${encodeURIComponent(id)}`),

  // LLM runtime.
  llmStatus: (role?: "local") => request<LLMProviderStatus>("GET", `/api/llm/status${role ? "?role=local" : ""}`),
  cloudPlanningStatus: () => request<CloudPlanningStatus>("GET", "/api/llm/cloud").then(checkedCloudStatus),
  modelConnectionKey: (connection: ModelConnection, api_key: string) => request<{ key_set: boolean }>("POST", "/api/llm/connections/key", { connection, api_key }),
  modelConnectionKeyStatus: (connection: ModelConnection) => request<{ key_set: boolean }>("POST", "/api/llm/connections/key", { connection }),
  modelConnectionModels: (connection: ModelConnection) => request<{ models: HostedModel[] }>("POST", "/api/llm/connections/models", { connection }),
  modelConnectionTest: (connection: ModelConnection) => request<{ ready: boolean; state?: string; message: string; provider: string; model: string; elapsed_ms?: number }>("POST", "/api/llm/connections/test", { connection }),
  cloudModels: () => request<CloudPlanningStatus>("GET", "/api/llm/cloud/models").then(checkedCloudStatus),
  cloudSignIn: (profile_id = "") => request<{ authorization_url: string }>("POST", "/api/llm/cloud/sign-in", { profile_id }),
  cloudCancelSignIn: () => request<CloudPlanningStatus>("DELETE", "/api/llm/cloud/sign-in").then(checkedCloudStatus),
  cloudSelect: (profile_id: string) => request<CloudPlanningStatus>("POST", "/api/llm/cloud/select", { profile_id }).then(checkedCloudStatus),
  cloudAccountDisconnect: (profile_id: string) => request<{ status: CloudPlanningStatus; revocation_confirmed: boolean }>("POST", "/api/llm/cloud/disconnect", { profile_id }),
  cloudDecisionsKey: (api_key: string) => request<CloudPlanningStatus>("PUT", "/api/llm/cloud/decisions-key", { api_key }).then(checkedCloudStatus),
  cloudTest: (provider: string, model: string) => request<CloudPlanningStatus>("POST", "/api/llm/cloud/test", { provider, model }).then(checkedCloudStatus),
  cloudWelcome: () => request<CloudPlanningStatus>("POST", "/api/llm/cloud/welcome", {}).then(checkedCloudStatus),
  cloudResetCredentials: () => request<CloudPlanningStatus>("POST", "/api/llm/cloud/reset-credentials", { confirm: true }).then(checkedCloudStatus),
  llmLoad: (role?: "local") => request<LLMProviderStatus>("POST", `/api/llm/load${role ? "?role=local" : ""}`, {}),
  checkSetupLocalModel: () => request<{ ready: boolean; message: string; model: string }>("POST", "/api/llm/local/test", {}),
  llmUnload: (role?: "local") => request<LLMProviderStatus>("POST", `/api/llm/unload${role ? "?role=local" : ""}`, {}),
  llmDuplicates: () => request<ManagedLLMDuplicateSnapshot>("GET", "/api/llm/duplicates"),
  terminateLLMDuplicates: (pids: number[]) =>
    request<ManagedLLMDuplicateSnapshot>("POST", "/api/llm/duplicates/terminate", { pids }),
  llmModels: () => request<LLMModelManagerSnapshot>("GET", "/api/llm/models"),
  buildManagedLlamaRuntime: (backend: "auto" | "cpu" | "cuda") =>
    request<{ build: ManagedLlamaRuntimeBuild }>("POST", "/api/llm/runtime/build", { backend }),
  cancelManagedLlamaRuntimeBuild: () =>
    request<{ build: ManagedLlamaRuntimeBuild }>("DELETE", "/api/llm/runtime/build"),
  ollamaModels: () => request<{ available: boolean; models: OllamaModelInfo[]; message?: string }>("GET", "/api/llm/ollama/models"),
  scanOllamaModels: (path: string) => request<OllamaModelScan>("POST", "/api/llm/ollama/scan", { path }),
  importOllamaModel: (path: string, candidate_id: string) =>
    request<{ import: LLMModelImport }>("POST", "/api/llm/imports/ollama", { path, candidate_id }),
  importGGUFModel: (path: string, display_name: string) =>
    request<{ import: LLMModelImport }>("POST", "/api/llm/imports/gguf", { path, display_name }),
  llmCatalog: () => request<LLMCatalog>("GET", "/api/llm/catalog"),
  downloadCatalogModel: (id: string) =>
    request<{ import: LLMModelImport }>("POST", "/api/llm/imports/catalog", { id }),
  llmImport: (id: string) => request<{ import: LLMModelImport }>("GET", `/api/llm/imports/${encodeURIComponent(id)}`),
  cancelLLMImport: (id: string) => request<{ import: LLMModelImport }>("DELETE", `/api/llm/imports/${encodeURIComponent(id)}`),
  deleteLLMModel: (id: string) => request<null>("DELETE", `/api/llm/models/${encodeURIComponent(id)}`),
  setModelTemplateFix: (id: string, enabled: boolean) =>
    request<ManagedLLMModel>("POST", `/api/llm/models/${encodeURIComponent(id)}/template-fix`, { enabled }),
  modelCheck: () => request<ModelCheckReport>("GET", "/api/llm/model-check"),
  startModelCheck: () => request<ModelCheckReport>("POST", "/api/llm/model-check"),
  cancelModelCheck: () => request<ModelCheckReport>("DELETE", "/api/llm/model-check"),

  // Settings.
  getSettings: () => request<{ settings: PublicSettings; status?: { loaded_at: string }; credential_revision?: string }>("GET", "/api/settings"),
  saveSettings: (patch: import("../util/settings-draft").SettingsPatch) => request<{ settings: PublicSettings }>("PATCH", "/api/settings", patch),
  setLabsEnabled: (enabled:boolean) => request<{enabled:boolean}>("PUT", "/api/settings/labs", {enabled}),
  // The Chat motion card: the mode, plus the Pattern library's two options.
  setLLMMotionMode: (mode: "dynamic" | "pattern" | "layered" | "creative_v2" | "off", options: { area_focus?: boolean; experimental_patterns?: boolean } = {}) =>
    request<{ settings: PublicSettings; mode: string }>("PUT", "/api/settings/llm-motion-mode", { mode, ...options }),
  pickHostPath: (kind: "executable" | "gguf" | "wav" | "file" | "directory", current: string) =>
    request<{ path: string; canceled: boolean }>("POST", "/api/host/path-picker", { kind, current }),
  saveConnectionKey: (connection_key: string) =>
    request<{ settings: PublicSettings }>("PUT", "/api/settings/device/connection-key", { connection_key }),
  // Settings > Devices saves each device option as it changes.
  saveDeviceOptions: (patch: DeviceOptionsPatch) =>
    request<{ settings: PublicSettings }>("PATCH", "/api/settings/device", patch),
  saveServerPort: (port: number) => request<{ settings: PublicSettings }>("PUT", "/api/settings/server", { port }),
  resetSettings: () => request<{ settings: PublicSettings }>("POST", "/api/settings/reset", {}),
  updateStatus: (refresh = false) => request<UpdateStatus>("GET", `/api/update${refresh ? "?refresh=1" : ""}`),

  // First-run setup. Product choices remain available after onboarding, so
  // these endpoints are also the repair/install path from Settings.
  setupStatus: (overrides?: { chat_mode?: string; chat_model_id?: string; local_backup?: boolean; voice_module?: string; voice_device?: string }) => {
    const params = new URLSearchParams();
    if (overrides?.chat_mode) params.set("chat_mode", overrides.chat_mode);
    if (overrides?.chat_model_id) params.set("chat_model_id", overrides.chat_model_id);
    if (overrides?.local_backup) params.set("local_backup", "1");
    if (overrides?.voice_module) params.set("voice_module", overrides.voice_module);
    if (overrides?.voice_device) params.set("voice_device", overrides.voice_device);
    const query = params.toString();
    return request<SetupStatus>("GET", query ? `/api/setup?${query}` : "/api/setup");
  },
  checkSetupQwenReference: (wav: string, signal?: AbortSignal) =>
    request<{ duration_ms: number }>("POST", "/api/setup/qwen/reference/check", { wav }, signal),
  setupFailureReport: (id: string) => download(`/api/setup/install/${encodeURIComponent(id)}/report`, "magichandy-install-failure.json"),
  saveSetupPreferences: (body: {
    edge_keyboard_preset?: import("./edge-types").EdgePreset;
    ui_locale?: string;
    chat_locale?: string;
    device_owner?: string;
    handy_model?: string;
    connection_key?: string;
    llm?: PublicSettings["llm"];
  }) => request<{ settings: PublicSettings }>("PUT", "/api/setup/preferences", body),
  installSetupLlama: (backend: "auto" | "cpu" | "cuda") =>
    request<{ installation: SetupJob }>("POST", "/api/setup/llm/install", { backend }),
  installSetupParakeet: () =>
    request<{ installation: SetupJob }>("POST", "/api/setup/parakeet/install", {}),
  installSetupASR: (model: import("./setup-assessment-types").LocalASRModel, device?: import("./setup-assessment-types").ASRDevice) =>
    request<{ installation: SetupJob }>("POST", "/api/setup/asr/install", { model, ...(device ? { device } : {}) }),
  installSetupVoice: (module: string, device: "cpu" | "cuda", auto_launch: boolean) =>
    request<{ installation: SetupJob }>("POST", "/api/setup/voice/install", { module, device, auto_launch }),
  updateTTSModule: (update_id: string) =>
    request<{ installation: SetupJob }>("POST", "/api/voice/module/update", { update_id }),
  cancelTTSModuleUpdate: (job_id: string) =>
    request<{ installation: SetupJob }>("DELETE", "/api/voice/module/update", { job_id }),
  upgradeASRModel: (update_id: string) =>
    request<{ installation: SetupJob }>("POST", "/api/voice/asr/upgrade", { update_id }),
  cancelASRModelUpgrade: (job_id: string) =>
    request<{ installation: SetupJob }>("DELETE", "/api/voice/asr/upgrade", { job_id }),
  retrySetupPlan: () => request<{ installation: SetupJob }>("POST", "/api/setup/install/retry", {}),
  installSetupPlan: (plan: SetupInstallPlan) =>
    request<{ installation: SetupJob }>("POST", "/api/setup/install", plan),
  cancelSetupInstall: (jobId?: string) =>
    request<{ installation: SetupJob }>("DELETE", "/api/setup/install", jobId ? { job_id: jobId } : undefined),
  completeSetup: (allow_unready_llm = false) => request<{ settings: PublicSettings; signed_out?: boolean }>("POST", "/api/setup/complete", { allow_unready_llm }),

  // Provider checks are diagnostic-only. Cloud Connect/Disconnect own the
  // controller-gated command lifecycle.
  connectionCheck: (owner: "cloud" | "bluetooth") =>
    request<ConnectionCheckResult>(`POST`, `/api/transport/${owner}/check`, {}),
  cloudConnect: () => request<ConnectionCheckResult>("POST", "/api/transport/cloud/connect", {}),
  cloudDisconnect: () => request<CloudDisconnectResponse>("POST", "/api/transport/cloud/disconnect", {}),

  // Intiface Central session. Device indices are scoped to this discovery
  // session, so selection deliberately remains runtime state rather than a setting.
  nativeBluetoothStatus: () => request<NativeBluetoothSnapshot>("GET", "/api/transport/native-bluetooth/status"),
  nativeBluetoothConnect: () => request<NativeBluetoothSnapshot>("POST", "/api/transport/native-bluetooth/connect", {}),
  nativeBluetoothDisconnect: () => request<NativeBluetoothSnapshot>("POST", "/api/transport/native-bluetooth/disconnect", {}),
  nativeBluetoothForget: () => request<NativeBluetoothSnapshot>("POST", "/api/transport/native-bluetooth/forget", {}),
  coyoteStatus: (signal?: AbortSignal) => request<CoyoteTransportSnapshot>("GET", "/api/transport/coyote/status", undefined, signal),
  coyoteConnect: (candidateID?: string) => request<CoyoteTransportSnapshot>("POST", "/api/transport/coyote/connect", { candidate_id: candidateID }),
  coyoteDiscover: () => request<{ candidates: { id: string; name: string; rssi: number; identification: "remembered" | "name_match" | "possible" }[] }>("POST", "/api/transport/coyote/discover", {}),
  coyoteDisconnect: () => request<CoyoteTransportSnapshot>("POST", "/api/transport/coyote/disconnect", {}),
  coyoteStrength: (channel: "a" | "b", delta: number, stopSequence?: number) =>
    request<CoyoteTransportSnapshot>("POST", "/api/transport/coyote/strength", { channel, delta }, undefined,
      stopSequence === undefined ? undefined : { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  coyoteTest: (channel: "a" | "b", stopSequence: number) =>
    request<CoyoteTransportSnapshot>("POST", "/api/transport/coyote/test", { channel }, undefined,
      { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  coyoteZero: () => request<CoyoteTransportSnapshot>("POST", "/api/transport/coyote/zero", {}),
  // Autoblow's cloud devices (ADR 0069). The token has its own explicit Save.
  autoblowStatus: (signal?: AbortSignal) => request<AutoblowTransportSnapshot>("GET", "/api/transport/autoblow/status", undefined, signal),
  autoblowConnect: (device: AutoblowDevice) => request<AutoblowTransportSnapshot>("POST", "/api/transport/autoblow/connect", { device }),
  autoblowDisconnect: (device: AutoblowDevice) => request<AutoblowTransportSnapshot>("POST", "/api/transport/autoblow/disconnect", { device }),
  autoblowTest: (device: AutoblowDevice, stopSequence: number) =>
    request<AutoblowTransportSnapshot>("POST", "/api/transport/autoblow/test", { device }, undefined,
      { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  vacuglideStroke: (direction: "longer" | "shorter", stopSequence?: number) =>
    request<AutoblowTransportSnapshot>("POST", "/api/transport/autoblow/stroke", { direction }, undefined,
      stopSequence === undefined ? undefined : { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  saveAutoblowToken: (device: AutoblowDevice, token: string) =>
    request<{ settings: PublicSettings }>("PUT", "/api/settings/device/autoblow-token", { device, token }),
  // Additional Handys take include and exclude by their instance ID; adding
  // and removing one goes through /api/settings/handys.
  changeDeviceConnection: (device: DeviceId, action: "add" | "remove" | "include" | "exclude") =>
    request<{ settings: PublicSettings }>("PUT", "/api/settings/device/connections", { device, action }),
  // Adding saves another Handy ready to set up: it never connects it or adds
  // it to playback. The backend names it and returns its ID.
  addHandy: (body: { name?: string; method?: HandyConnectionMethod; handy_model?: HandyModel } = {}) =>
    request<{ settings: PublicSettings; device_id: HandyInstanceId }>("POST", "/api/settings/handys", body),
  updateHandy: (id: HandyInstanceId, patch: HandyConnectionPatch) =>
    request<{ settings: PublicSettings }>("PATCH", `/api/settings/handys/${encodeURIComponent(id)}`, patch),
  removeHandy: (id: HandyInstanceId) =>
    request<{ settings: PublicSettings }>("DELETE", `/api/settings/handys/${encodeURIComponent(id)}`),
  handyConnections: (signal?: AbortSignal) => request<{ connections: HandyConnectionState[] }>("GET", "/api/transport/handys", undefined, signal),
  // Discovery and a chosen candidate serve the primary Handy too, for when
  // several Handys advertise nearby.
  handyDiscover: (id: "handy" | HandyInstanceId) =>
    request<{ candidates: HandyCandidate[] }>("POST", `/api/transport/handys/${encodeURIComponent(id)}/discover`, {}),
  handyConnect: (id: "handy" | HandyInstanceId, candidateID?: string) =>
    request<HandyConnectionState>("POST", `/api/transport/handys/${encodeURIComponent(id)}/connect`, candidateID ? { candidate_id: candidateID } : {}),
  handyDisconnect: (id: HandyInstanceId) =>
    request<HandyConnectionState>("POST", `/api/transport/handys/${encodeURIComponent(id)}/disconnect`, {}),
  handySelect: (id: HandyInstanceId, device_index: number, actuator_index: number) =>
    request<HandyConnectionState>("POST", `/api/transport/handys/${encodeURIComponent(id)}/select`, { device_index, actuator_index }),
  handyForget: (id: HandyInstanceId) =>
    request<HandyConnectionState>("POST", `/api/transport/handys/${encodeURIComponent(id)}/forget`, {}),
  setDeviceOutput: (output: DeviceOutput) =>
    request<{ settings: PublicSettings }>("PUT", "/api/settings/device/output", { output }),
  setEstimSafety: (acknowledged: boolean) =>
    request<{ settings: PublicSettings }>("PUT", "/api/settings/estim/safety", { acknowledged }),
  intifaceStatus: (signal?: AbortSignal) => request<IntifaceTransportSnapshot>("GET", "/api/transport/intiface/status", undefined, signal),
  // Each device that reaches Intiface holds a lease on the one shared
  // connection; no device means the Handy, as older builds sent.
  intifaceConnect: (device?: "handy" | "vibrator") =>
    request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/connect", device ? { device } : {}),
  intifaceDisconnect: (device?: "handy" | "vibrator") =>
    request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/disconnect", device ? { device } : {}),
  intifaceStartScan: () => request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/scan", {}),
  intifaceStopScan: () => request<IntifaceTransportSnapshot>("DELETE", "/api/transport/intiface/scan"),
  intifaceSelect: (device_index: number, actuator_index: number) =>
    request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/select", { device_index, actuator_index }),
  vibratorSelect: (device_index: number) =>
    request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/vibrator/select", { device_index }),
  // Resume now lifts the pause Stop left. Like a test, it carries the Stop
  // sequence, so one prepared before another Stop is refused.
  vibratorResume: (stopSequence: number) =>
    request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/vibrator/resume", {}, undefined,
      { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),
  vibratorTest: (stopSequence: number) =>
    request<IntifaceTransportSnapshot>("POST", "/api/transport/intiface/vibrator/test", {}, undefined,
      { [STOP_SEQUENCE_HEADER]: String(stopSequence) }),

  // Browser Bluetooth bridge. React owns only the browser/device session; all
  // motion commands still come from backend bridge commands.
  bluetoothStatus: () => request<BluetoothStatusResponse>("GET", "/api/transport/bluetooth/status"),
  postBluetoothStatus: (status: BluetoothClientStatus, gateway?: BluetoothGatewaySnapshot) =>
    request<BluetoothStatusResponse>("POST", "/api/transport/bluetooth/status", status, undefined, bluetoothGatewayHeaders(gateway)),
  bluetoothConnect: (status: BluetoothClientStatus) =>
    request<BluetoothStatusResponse>("POST", "/api/transport/bluetooth/connect", status),
  bluetoothDisconnect: (client_id: string, message?: string, gateway?: BluetoothGatewaySnapshot) =>
    request<BluetoothStatusResponse>("POST", "/api/transport/bluetooth/disconnect", { client_id, message }, undefined, bluetoothGatewayHeaders(gateway)),
  bluetoothCommands: (bridgeClientId: string, waitSeconds: number, signal?: AbortSignal, gateway?: BluetoothGatewaySnapshot) =>
    request<BluetoothCommandsResponse>(
      "GET",
      `/api/transport/bluetooth/commands?client_id=${encodeURIComponent(bridgeClientId)}&wait=${waitSeconds}`,
      undefined, signal, bluetoothGatewayHeaders(gateway),
    ),
  bluetoothAck: (bridgeClientId: string, payload: BluetoothAckPayload, gateway?: BluetoothGatewaySnapshot) =>
    request<{ status: string; bluetooth: BluetoothStatusResponse["bluetooth"] }>("POST", "/api/transport/bluetooth/ack", {
      client_id: bridgeClientId,
      ...payload,
    }, undefined, bluetoothGatewayHeaders(gateway)),

  // Backend-owned chat sessions and their non-destructive per-client cursors.
  getChatSessions: () => request<ChatSessionsResponse>("GET", "/api/chat/sessions"),
  createChatSession: (discardCurrentUnsaved = false) =>
    request<ChatSessionsResponse>("POST", "/api/chat/sessions", { discard_current_unsaved: discardCurrentUnsaved }),
  activateChatSession: (sessionId: string, discardCurrentUnsaved = false) => {
    const query = discardCurrentUnsaved ? "?discard_current_unsaved=true" : "";
    return request<ChatSessionsResponse>("PUT", `/api/chat/sessions/${encodeURIComponent(sessionId)}/active${query}`, {});
  },
  saveChatSession: (sessionId: string) =>
    request<ChatSessionsResponse>("PUT", `/api/chat/sessions/${encodeURIComponent(sessionId)}/save`, {}),
  deleteChatSession: (sessionId: string) =>
    request<ChatSessionsResponse>("DELETE", `/api/chat/sessions/${encodeURIComponent(sessionId)}`),
  getChatMessages: (sessionId: string, after = 0, recovery?: { revision?: number; snapshot?: ChatMessagesResponse["snapshot"]; signal?: AbortSignal }) => {
    const query = new URLSearchParams({ session_id: sessionId, recent: "true" });
    if (recovery?.revision !== undefined) query.set("after_revision", String(recovery.revision));
    else if (after > 0) query.set("after", String(after));
    if (recovery?.snapshot) {
      query.set("snapshot_revision", String(recovery.snapshot.revision));
      query.set("snapshot_pruned_revision", String(recovery.snapshot.pruned_revision));
      query.set("snapshot_first_seq", String(recovery.snapshot.first_seq));
    }
    return request<ChatMessagesResponse>("GET", `/api/chat/messages?${query.toString()}`, undefined, recovery?.signal);
  },
  advanceChatCursor: (sessionId: string, seq: number, recovery?: { revision?: number; epoch?: string; signal?: AbortSignal }) =>
    request<{ cursor: number; cursor_revision?: number; session_id: string }>("POST", "/api/chat/cursor", {
      session_id: sessionId, seq, revision: recovery?.revision, server_epoch: recovery?.epoch,
    }, recovery?.signal),

  // Voice workers (optional; the app runs fully without them).
  voiceStatus: () =>
    request<{ voice: VoiceState; requests?: VoiceRequestSnapshot[] }>("GET", "/api/voice/status"),
  voiceWorkerStart: (role: "tts" | "asr") =>
    request<{ worker: VoiceWorkerStatus }>("POST", `/api/voice/workers/${role}/start`),
  voiceWorkerStop: (role: "tts" | "asr") =>
    request<{ worker: VoiceWorkerStatus }>("POST", `/api/voice/workers/${role}/stop`),
  voiceWorkerRestart: (role: "tts" | "asr") =>
    request<{ worker: VoiceWorkerStatus }>("POST", `/api/voice/workers/${role}/restart`),
  voiceWorkerModel: (role: "tts" | "asr", loaded: boolean) =>
    request<{ model_state?: string; worker: VoiceWorkerStatus }>("POST", `/api/voice/workers/${role}/model`, { loaded }),
  voiceWorkerTest: (role: "tts" | "asr", body: { text: string; delay_ms: number }) =>
    request<{ request: VoiceRequestSnapshot }>("POST", `/api/voice/workers/${role}/test`, body),
  voiceRequest: (id: string, signal?: AbortSignal, waitForTranscript = false) =>
    request<{ request: VoiceRequestSnapshot }>("GET", `/api/voice/requests/${encodeURIComponent(id)}${waitForTranscript ? "?wait=1" : ""}`, undefined, signal),
  voiceRequestCancel: (id: string) =>
    request<{ request: VoiceRequestSnapshot }>("POST", `/api/voice/requests/${encodeURIComponent(id)}/cancel`),
  voiceRequestPlayed: (id: string) =>
    request<{ acknowledged: boolean }>("POST", `/api/voice/requests/${encodeURIComponent(id)}/played`),
  voiceTranscribe: (audio: Blob, format: string, stopSequence?: number, signal?: AbortSignal) => uploadVoiceTranscription(audio, format, stopSequence, signal),
  saveVoicePreferences: (speak_replies: boolean) =>
    request<{ speak_replies: boolean }>("PUT", "/api/voice/preferences", { speak_replies }),
  // ElevenLabs catalog: the saved key (or a typed one for the account check)
  // stays on the backend; responses never contain it.
  elevenLabsAccount: (typed?: { api_key?: string; voice_id?: string }, signal?: AbortSignal) =>
    typed ? request<ElevenLabsAccount>("POST", "/api/voice/elevenlabs/account", typed, signal)
      : request<ElevenLabsAccount>("GET", "/api/voice/elevenlabs/account", undefined, signal),
  elevenLabsModels: (signal?: AbortSignal) =>
    request<{ models: ElevenLabsModel[] }>("GET", "/api/voice/elevenlabs/models", undefined, signal),
  elevenLabsVoices: (query: Record<string, string>, signal?: AbortSignal) =>
    request<ElevenLabsVoicePage>("GET", `/api/voice/elevenlabs/voices?${new URLSearchParams(query)}`, undefined, signal),
  elevenLabsLibrary: (query: Record<string, string>, signal?: AbortSignal) =>
    request<ElevenLabsLibraryPage>("GET", `/api/voice/elevenlabs/library?${new URLSearchParams(query)}`, undefined, signal),
  elevenLabsAddVoice: (body: { public_owner_id: string; voice_id: string; name: string }) =>
    request<{ voice_id: string }>("POST", "/api/voice/elevenlabs/library/add", body),
  elevenLabsPreview: async (url: string, signal?: AbortSignal): Promise<Blob> => {
    const res = await fetch(`/api/voice/elevenlabs/preview?${new URLSearchParams({ url })}`, { signal });
    if (!res.ok) throw new ApiError(`Preview failed (${res.status})`, res.status, null);
    return res.blob();
  },
  saveFreestylePreferences: (freestyle: FreestyleSettings) =>
    request<{ freestyle: FreestyleSettings }>("PUT", "/api/modes/freestyle/preferences", freestyle),
  saveAutopilotPreferences: (autopilot: AutopilotSettings) =>
    request<{ autopilot: AutopilotSettings }>("PUT", "/api/modes/autopilot/preferences", autopilot),
  saveVoiceInputPreferences: (patch: Partial<{
    input_mode: "hands_free" | "hold";
    input_sensitivity: number;
    input_silence_ms: number;
    input_noise_suppression: boolean;
    input_audio_processing: "auto" | "browser" | "raw";
  }>) => request<{
    input_mode: "hands_free" | "hold";
    input_sensitivity: number;
    input_silence_ms: number;
    input_noise_suppression: boolean;
    input_audio_processing?: "auto" | "browser" | "raw";
  }>("PUT", "/api/voice/input-preferences", patch),
  // Lease-gated audio: only the active controller may fetch a clip.
  voiceRequestAudioChunk: (id: string, offset: number, signal?: AbortSignal) =>
    request<{ data: string | null; format: string; state: string; offset: number; next_offset: number; done: boolean; error?: { message: string } }>(
      "GET", `/api/voice/requests/${encodeURIComponent(id)}/audio-chunk?offset=${offset}`, undefined, signal),
  voiceRequestAudio: async (id: string, signal?: AbortSignal): Promise<Blob> => {
    const res = await fetch(`/api/voice/requests/${encodeURIComponent(id)}/audio`, {
      headers: { ...controllerRequestHeaders() },
      signal,
    });
    if (!res.ok) throw new ApiError(`Audio fetch failed (${res.status})`, res.status, null);
    return res.blob();
  },

  exportTrace: () => request("GET", "/api/traces"),
  exportLastMotionTrace: () => request("GET", "/api/traces/last-motion"),
  exportDiagnosticReport: (options: DiagnosticReportOptions, signal?: AbortSignal) =>
    download(`/api/diagnostics/report?${new URLSearchParams(Object.entries(options).map(([key, value]) => [key, String(value)]))}`, "magichandy-diagnostics.zip", signal),
};

async function importMotionContent(file: File, asKind: "pattern" | "program"): Promise<{ import: MotionImportResult }> {
  const path = `/api/library/import?filename=${encodeURIComponent(file.name)}&as=${asKind}`;
  const res = await fetch(path, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "application/json", ...controllerRequestHeaders() },
    body: file,
  });
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    const message = parsed && typeof parsed === "object" && "error" in parsed ? String((parsed as { error: unknown }).error) : `Import failed (${res.status})`;
    throw new ApiError(message, res.status, parsed);
  }
  return parsed as { import: MotionImportResult };
}

async function download(path: string, fallbackFilename = "motion-content.json", signal?: AbortSignal): Promise<{ blob: Blob; filename: string }> {
  const res = await fetch(path, { headers: { ...controllerRequestHeaders() }, signal });
  if (!res.ok) {
    const body = await res.json().catch(() => null) as { error?: string } | null;
    throw new ApiError(body?.error || `Export failed (${res.status})`, res.status, body);
  }
  const disposition = res.headers.get("Content-Disposition") ?? "";
  const match = disposition.match(/filename="?([^";]+)"?/i);
  return { blob: await res.blob(), filename: match?.[1] ?? fallbackFilename };
}

function bluetoothGatewayHeaders(gateway?: BluetoothGatewaySnapshot): Record<string, string> {
  if (!gateway?.required) return {};
  if (!gateway.owned || !gateway.epoch || !Number.isSafeInteger(gateway.generation) || gateway.generation! <= 0) {
    throw new ApiError("Bluetooth gateway access ended; reconnect from the device browser.", 409, null);
  }
  return { "X-MagicHandy-Gateway-Epoch": gateway.epoch, "X-MagicHandy-Gateway-Generation": String(gateway.generation) };
}

// Chat is a POST SSE stream; parse named events off the response body.
export async function streamChat(
  sessionId: string,
  message: string,
  onEvent: (e: ChatStreamEvent) => void,
  signal?: AbortSignal,
  stopSequence?: number,
  /** Beside an open video: what drives the device when the chat does not. */
  motionOwner?: "script" | "off",
): Promise<void> {
  return streamChatRequest("/api/chat/stream", motionOwner ? { session_id: sessionId, message, motion_owner: motionOwner } : { session_id: sessionId, message }, onEvent, signal, stopSequence);
}

// A repair refers to the server's retained failure, never a client-supplied
// prompt or response. It uses the same controller/Stop fencing and SSE reader.
export async function streamChatRepair(
  sessionId: string,
  failureId: number,
  onEvent: (e: ChatStreamEvent) => void,
  signal?: AbortSignal,
  stopSequence?: number,
  motionOwner?: "script" | "off",
): Promise<void> {
  return streamChatRequest("/api/chat/repair", motionOwner ? { session_id: sessionId, failure_id: failureId, motion_owner: motionOwner } : { session_id: sessionId, failure_id: failureId }, onEvent, signal, stopSequence);
}

async function streamChatRequest(path: string, body: Record<string, unknown>, onEvent: (e: ChatStreamEvent) => void, signal?: AbortSignal, stopSequence?: number): Promise<void> {
  const headers: Record<string, string> = { "Content-Type": "application/json", ...controllerRequestHeaders() };
  if (stopSequence !== undefined) headers["X-MagicHandy-Stop-Sequence"] = String(stopSequence);
  const res = await fetch(path, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
    signal,
  });
  if (!res.ok) {
    let message = `Chat request failed (${res.status})`;
    try {
      const body = await res.json();
      if (body && typeof body === "object" && "error" in body) message = String((body as { error: unknown }).error);
    } catch {
      // Keep the status-based fallback.
    }
    throw new ApiError(message, res.status, null);
  }
  if (!res.body) throw new ApiError("chat stream unavailable", res.status, null);
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let completed = false;
  const dispatch = (frame: string) => {
    const parsed = parseSSEFrame(frame, res.status);
    if (!parsed) return;
    onEvent(parsed);
    if (parsed.event === "done") completed = true;
  };
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      for (;;) {
        const boundary = nextSSEBoundary(buffer);
        if (!boundary) break;
        dispatch(buffer.slice(0, boundary.index));
        buffer = buffer.slice(boundary.index + boundary.length);
      }
    }
    buffer += decoder.decode();
    if (buffer.trim()) dispatch(buffer);
  } finally {
    reader.releaseLock();
  }
  if (!completed) throw new ApiError("Chat stream ended before completion.", res.status, null);
}

function nextSSEBoundary(buffer: string): { index: number; length: number } | null {
  const match = /\r\n\r\n|\n\n|\r\r/.exec(buffer);
  return match ? { index: match.index, length: match[0].length } : null;
}

function parseSSEFrame(frame: string, status: number): ChatStreamEvent | null {
  let event = "message";
  const dataLines: string[] = [];
  for (const line of frame.split(/\r\n|\r|\n/)) {
    if (!line || line.startsWith(":")) continue;
    const colon = line.indexOf(":");
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? "" : line.slice(colon + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    if (field === "event") event = value;
    if (field === "data") dataLines.push(value);
  }
  if (!dataLines.length) return null;
  try {
    return { event, data: JSON.parse(dataLines.join("\n")) } as ChatStreamEvent;
  } catch {
    throw new ApiError("Chat stream contained malformed JSON.", status, null);
  }
}
