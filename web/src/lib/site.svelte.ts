// Installation details from GET /api/info, set per installation in config.yaml: the title, the
// reactions participants can send and the default of the noise filter. Reactive, so the lobby and
// the room follow them.

export const DEFAULT_TITLE = 'kunveno';
// Must match config.DefaultReactions on the server.
export const DEFAULT_REACTIONS = ['👍', '👎', '👏', '😂', '❤️', '🎉', '😮', '🤔', '☕', '👋'];

// Sign-in (auth.enabled) and a button per provider; off unless the server says so.
export type Provider = { type: string; label: string };
export type Auth = { enabled: boolean; providers: Provider[] };
const MAX_PROVIDERS = 8;
const MAX_LABEL = 40;
// A provider type names a path segment of /auth/<type>/start.
const PROVIDER_TYPE = /^[a-z0-9-]{1,32}$/;

export type Info = { title: string; reactions: string[]; noiseSuppression: boolean; notesEnabled: boolean; notesLive: boolean; recordingEnabled: boolean; facilitatorEnabled: boolean; reconnectGrace: number; shareMaxKbps: number; auth: Auth;
  // Meeting documents (documents.enabled)
  documentsEnabled: boolean };

// authFrom reads the sign-in block defensively: anything malformed means sign-in off.
function authFrom(v: unknown): Auth {
  const a = v as { enabled?: unknown; providers?: unknown } | null;
  if (typeof a !== 'object' || a === null || a.enabled !== true) return { enabled: false, providers: [] };
  const list = Array.isArray(a.providers) ? (a.providers as { type?: unknown; label?: unknown }[]) : [];
  const providers = list
    .filter((p) => typeof p?.type === 'string' && PROVIDER_TYPE.test(p.type) && typeof p.label === 'string' && p.label !== '' && [...p.label].length <= MAX_LABEL)
    .slice(0, MAX_PROVIDERS)
    .map((p) => ({ type: p.type as string, label: p.label as string }));
  return { enabled: true, providers };
}

// Seconds a disconnected peer connection may stay so before the session restarts; must match
// config.DefaultReconnectGrace on the server (media.reconnect_grace, 3..120).
export const DEFAULT_RECONNECT_GRACE = 15;

// Bitrate cap of a shared screen in kbit/s; must match config.DefaultShareMaxKbps on the server
// (media.share_max_kbps, 200..20000).
export const DEFAULT_SHARE_MAX_KBPS = 2500;

export function infoFrom(info: unknown): Info {
  const v = (info ?? {}) as { title?: unknown; reactions?: unknown; noise_suppression?: unknown; notes?: unknown; notes_live?: unknown; recording?: unknown; facilitator?: unknown; reconnect_grace?: unknown; share_max_kbps?: unknown; auth?: unknown; documents?: unknown };
  const title = typeof v.title === 'string' && v.title.trim() !== '' ? v.title.trim() : DEFAULT_TITLE;
  const list = Array.isArray(v.reactions)
    ? v.reactions.filter((e): e is string => typeof e === 'string' && e !== '' && new TextEncoder().encode(e).length <= 16)
    : [];
  const notesEnabled = v.notes === true;
  const g = v.reconnect_grace;
  const reconnectGrace = typeof g === 'number' && Number.isInteger(g) && g >= 3 && g <= 120 ? g : DEFAULT_RECONNECT_GRACE;
  const k = v.share_max_kbps;
  const shareMaxKbps = typeof k === 'number' && Number.isInteger(k) && k >= 200 && k <= 20000 ? k : DEFAULT_SHARE_MAX_KBPS;
  return {
    reconnectGrace, shareMaxKbps,
    title, reactions: list.length > 0 ? list : DEFAULT_REACTIONS, noiseSuppression: v.noise_suppression === true,
    notesEnabled, notesLive: notesEnabled && v.notes_live === true, recordingEnabled: v.recording === true, facilitatorEnabled: v.facilitator === true,
    auth: authFrom(v.auth),
    documentsEnabled: v.documents === true,
  };
}

class Site {
  title = $state(DEFAULT_TITLE);
  reactions = $state<string[]>(DEFAULT_REACTIONS);
  noiseSuppression = $state(false);
  // Meeting notes (notes.enabled; the kunveno-notes add-on): false hides every notes control.
  notesEnabled = $state(false);
  notesLive = $state(false);
  // Meeting recording (recording.enabled; the kunveno-recorder add-on)
  recordingEnabled = $state(false);
  // Stand-up facilitator bot (facilitator.enabled)
  facilitatorEnabled = $state(false);
  // Meeting documents (documents.enabled)
  documentsEnabled = $state(false);
  // Seconds before a disconnected media connection restarts the session (media.reconnect_grace).
  reconnectGrace = $state(DEFAULT_RECONNECT_GRACE);
  // Bitrate cap of a shared screen in kbit/s (media.share_max_kbps).
  shareMaxKbps = $state(DEFAULT_SHARE_MAX_KBPS);
  // Sign-in (auth.enabled): off keeps the lobby open to everyone, as without it.
  auth = $state<Auth>({ enabled: false, providers: [] });
  // The details arrived at least once; until then the defaults are guesses.
  loaded = $state(false);
}

export const site = new Site();

// How long the page waits at start-up for /api/info and /auth/me before going on with what it has,
// so a server that hangs never leaves the page empty.
export const STARTUP_TIMEOUT_MS = 3000;

// timeoutSignal aborts a request after ms; a plain timer, so tests can drive it.
export function timeoutSignal(ms: number): AbortSignal {
  const c = new AbortController();
  setTimeout(() => c.abort(new DOMException('timed out', 'TimeoutError')), ms);
  return c.signal;
}

// loadInfo fetches the details and names the browser tab after the title; on failure or after
// STARTUP_TIMEOUT_MS the defaults stay and the lobby still works. Calls made while one is under
// way share it.
let loading: Promise<void> | null = null;
export function loadInfo(): Promise<void> {
  loading ??= fetchInfo().finally(() => (loading = null));
  return loading;
}

async function fetchInfo(): Promise<void> {
  try {
    const res = await fetch('/api/info', { signal: timeoutSignal(STARTUP_TIMEOUT_MS) });
    if (!res.ok) throw new Error(`info ${res.status}`);
    const info = infoFrom(await res.json());
    site.title = info.title;
    site.reactions = info.reactions;
    site.noiseSuppression = info.noiseSuppression;
    site.notesEnabled = info.notesEnabled;
    site.notesLive = info.notesLive;
    site.recordingEnabled = info.recordingEnabled;
    site.facilitatorEnabled = info.facilitatorEnabled;
    site.documentsEnabled = info.documentsEnabled;
    site.reconnectGrace = info.reconnectGrace;
    site.shareMaxKbps = info.shareMaxKbps;
    site.auth = info.auth;
    site.loaded = true;
  } catch {
    // keep the defaults
  }
  if (typeof document !== 'undefined') document.title = site.title;
}

// requireSignIn follows a refusal for want of a session (401 auth_required from the API or the
// WebSocket): sign-in is on whatever the details said or failed to say. Without known providers
// the details are fetched again for their buttons; sign-in stays on even if they still cannot be
// read, so the sign-in screen shows its unavailable state with a retry.
export async function requireSignIn(): Promise<void> {
  site.auth = { enabled: true, providers: site.auth.providers };
  if (site.auth.providers.length > 0) return;
  await loadInfo();
  site.auth = { enabled: true, providers: site.auth.providers };
}
