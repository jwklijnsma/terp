import type { EnginesResponse, Info, Job, JobInput, ServerStatus, Stats } from "./types";

const TOKEN_KEY = "terp.token";

// The token lives in sessionStorage: gone when the tab closes, never in a cookie
// (so no CSRF), and only sent in the Authorization header.
export function getToken(): string {
  try {
    return sessionStorage.getItem(TOKEN_KEY) ?? "";
  } catch {
    return memoryToken;
  }
}
let memoryToken = "";
export function setToken(t: string) {
  memoryToken = t;
  try {
    if (t) sessionStorage.setItem(TOKEN_KEY, t);
    else sessionStorage.removeItem(TOKEN_KEY);
  } catch {
    /* storage blocked: the in-memory copy is used */
  }
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public code = "",
  ) {
    super(message);
  }
}

let currentLang = "en";
export function setApiLang(l: string) {
  currentLang = l;
}

let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

async function request<T>(method: string, path: string, body?: BodyInit, json = true): Promise<T> {
  const headers: Record<string, string> = { "X-Terp-Lang": currentLang };
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== undefined && typeof body === "string") headers["Content-Type"] = "application/json";
  let resp: Response;
  try {
    resp = await fetch(path, { method, headers, body });
  } catch {
    throw new ApiError(0, "offline", "offline");
  }
  if (resp.status === 401) onUnauthorized();
  if (!resp.ok) {
    let msg = resp.statusText;
    let code = "";
    try {
      const e = await resp.json();
      msg = e.error ?? msg;
      code = e.code ?? "";
    } catch {
      /* not JSON */
    }
    throw new ApiError(resp.status, msg, code);
  }
  if (resp.status === 204) return undefined as T;
  return (json ? resp.json() : resp.text()) as Promise<T>;
}

export interface CreateJob {
  engine: string;
  input: JobInput;
  options: Record<string, unknown>;
  lang: string;
  server: string;
}

export const api = {
  info: () => request<Info>("GET", "/api/v1/info"),
  stats: () => request<Stats>("GET", "/api/v1/stats"),
  servers: () => request<{ servers: ServerStatus[] }>("GET", "/api/v1/servers"),
  engines: (lang: string) => request<EnginesResponse>("GET", `/api/v1/engines?lang=${encodeURIComponent(lang)}`),
  jobs: (q: { engine?: string; status?: string; limit?: number } = {}) => {
    const p = new URLSearchParams();
    if (q.engine) p.set("engine", q.engine);
    if (q.status) p.set("status", q.status);
    if (q.limit) p.set("limit", String(q.limit));
    return request<{ jobs: Job[] }>("GET", `/api/v1/jobs?${p}`);
  },
  job: (id: string) => request<Job>("GET", `/api/v1/jobs/${encodeURIComponent(id)}`),
  log: (id: string) => request<string>("GET", `/api/v1/jobs/${encodeURIComponent(id)}/log`, undefined, false),
  create: (job: CreateJob) => request<Job>("POST", "/api/v1/jobs", JSON.stringify(job)),
  upload: (job: CreateJob, file: File) => {
    const fd = new FormData();
    fd.set("engine", job.engine);
    fd.set("options", JSON.stringify(job.options));
    fd.set("lang", job.lang);
    fd.set("server", job.server);
    fd.set("file", file, file.name);
    return request<Job>("POST", "/api/v1/jobs", fd);
  },
  cancel: (id: string) => request<Job>("POST", `/api/v1/jobs/${encodeURIComponent(id)}/cancel`),
  remove: (id: string) => request<void>("DELETE", `/api/v1/jobs/${encodeURIComponent(id)}`),
};

/** Download a report file. Links can't carry the bearer token, so fetch it and save the blob. */
export async function download(id: string, name: string) {
  const headers: Record<string, string> = {};
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  const path = name.split("/").map(encodeURIComponent).join("/");
  const resp = await fetch(`/api/v1/jobs/${encodeURIComponent(id)}/files/${path}`, { headers });
  if (!resp.ok) throw new ApiError(resp.status, resp.statusText);
  const url = URL.createObjectURL(await resp.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name.split("/").pop() ?? "report";
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}
