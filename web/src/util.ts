import type { Key } from "./i18n";
import type { Finding, Job, JobInput, Severity } from "./types";
import { SEVERITIES } from "./types";

type T = (key: Key, vars?: Record<string, string | number>) => string;

/** Duration between two ISO times (or until now), e.g. "2m 5s". */
export function duration(t: T, start?: string, end?: string, now = Date.now()): string {
  if (!start) return "–";
  const ms = (end ? Date.parse(end) : now) - Date.parse(start);
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) return t("time.seconds", { n: s });
  if (s < 3600) return t("time.minutes", { m: Math.floor(s / 60), s: s % 60 });
  return t("time.hours", { h: Math.floor(s / 3600), m: Math.floor((s % 3600) / 60) });
}

/** "3 min ago" for recent times, a date for older ones. */
export function ago(t: T, iso: string, locale: string, now = Date.now()): string {
  const s = Math.round((now - Date.parse(iso)) / 1000);
  if (s < 45) return t("time.just_now");
  if (s < 3600) return t("time.ago_minutes", { n: Math.max(1, Math.round(s / 60)) });
  if (s < 86400) return t("time.ago_hours", { n: Math.round(s / 3600) });
  if (s < 7 * 86400) return t("time.ago_days", { n: Math.round(s / 86400) });
  try {
    return new Date(iso).toLocaleDateString(locale);
  } catch {
    return new Date(iso).toISOString().slice(0, 10);
  }
}

/** One line that says what a job looked at. */
export function inputLabel(inp: JobInput): string {
  switch (inp.kind) {
    case "upload":
      return inp.filename ?? "upload";
    case "git":
      return inp.url ? inp.url.replace(/^https:\/\//, "") + (inp.ref ? `@${inp.ref}` : "") : "git";
    case "path":
      return inp.path ?? "";
    case "text":
      return inp.filename && inp.filename !== "upload" ? inp.filename : firstLine(inp.text);
    case "question":
    case "scope":
      return firstLine(inp.text);
    case "pr":
      return `${inp.forge}:${inp.repo}#${inp.number}`;
    case "networks":
      return (inp.networks ?? []).join(", ");
    default:
      return "–";
  }
}

function firstLine(s?: string, max = 80): string {
  const line = (s ?? "").trim().split("\n")[0];
  return line.length > max ? line.slice(0, max - 1) + "…" : line;
}

export function isActive(j: Job): boolean {
  return j.status === "queued" || j.status === "running";
}

export function sortFindings(fs: Finding[]): Finding[] {
  const rank = (s: Severity) => SEVERITIES.indexOf(s);
  return [...fs].sort((a, b) => rank(a.severity) - rank(b.severity) || (a.file ?? "").localeCompare(b.file ?? "") || (a.line ?? 0) - (b.line ?? 0));
}

export function filterFindings(fs: Finding[], text: string, sev: Severity | ""): Finding[] {
  const q = text.trim().toLowerCase();
  return fs.filter(
    (f) =>
      (!sev || f.severity === sev) &&
      (!q || [f.rule, f.title, f.message, f.file, f.category, f.suggestion].some((v) => (v ?? "").toLowerCase().includes(q))),
  );
}

export function where(f: Finding): string {
  if (!f.file) return "";
  return f.line ? `${f.file}:${f.line}` : f.file;
}

/** Parse the networks textarea: one per line, commas also accepted. */
export function parseNetworks(s: string): string[] {
  return s
    .split(/[\n,]+/)
    .map((x) => x.trim())
    .filter(Boolean);
}

/** Small hash router: #/jobs/abc → ["jobs", "abc"]. */
export function parseRoute(hash: string): string[] {
  return hash
    .replace(/^#\/?/, "")
    .split("/")
    .filter(Boolean)
    .map((p) => {
      try {
        return decodeURIComponent(p);
      } catch {
        return p;
      }
    });
}

export function go(...parts: string[]) {
  window.location.hash = "#/" + parts.map(encodeURIComponent).join("/");
}
