import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useI18n } from "./i18n";
import type { Finding, PlanStep, Result, Severity, Status } from "./types";
import { SEVERITIES } from "./types";
import { filterFindings, sortFindings } from "./util";

/** The app badge, like the sibling tools: a rounded square with a terp mound. */
export function Logo({ size = 30 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true" className="logo">
      <rect width="32" height="32" rx="7" fill="var(--accent)" />
      <path d="M4 25 Q16 11 28 25 Z" fill="var(--accent-text)" />
      <path d="M13 19.5 L16 16.8 L19 19.5 L19 22.5 L13 22.5 Z" fill="var(--accent)" />
      <circle cx="25" cy="8" r="2.6" fill="#e9b949" />
    </svg>
  );
}

export function Dot({ ok, busy }: { ok?: boolean; busy?: boolean }) {
  return <span className={`dot ${busy ? "busy" : ok ? "up" : "down"}`} aria-hidden="true" />;
}

export function StatusBadge({ status }: { status: Status }) {
  const { t } = useI18n();
  return (
    <span className={`badge status-${status}`}>
      {status === "running" && <span className="spinner" aria-hidden="true" />}
      {t(`status.${status}`)}
    </span>
  );
}

export function SevLabel({ sev }: { sev: Severity }) {
  const { t } = useI18n();
  return (
    <span className={`sevlabel fg-${sev}`}>
      <span className={`sq bg-${sev}`} aria-hidden="true" />
      {t(`sev.${sev}`)}
    </span>
  );
}

/** A thin stacked bar of severities, as in the sidebars of ansreview and vulnboard. */
export function SevBar({ counts }: { counts?: Partial<Record<Severity, number>> }) {
  if (!counts) return null;
  const total = SEVERITIES.reduce((n, s) => n + (counts[s] ?? 0), 0);
  if (!total) return <div className="sevbar empty" />;
  return (
    <div className="sevbar" aria-hidden="true">
      {SEVERITIES.map((s) => (counts[s] ? <span key={s} className={`bg-${s}`} style={{ flexGrow: counts[s] }} /> : null))}
    </div>
  );
}

/** Small coloured count chips for lists. */
export function Counts({ counts }: { counts?: Partial<Record<Severity, number>> }) {
  if (!counts) return null;
  const shown = SEVERITIES.filter((s) => (counts[s] ?? 0) > 0);
  if (!shown.length) return null;
  return (
    <span className="counts">
      {shown.map((s) => (
        <span key={s} className={`count bg-${s}`} title={s}>
          {counts[s]}
        </span>
      ))}
    </span>
  );
}

/** The five severity tiles on top of the findings. Clicking one filters. */
export function SevTiles({ counts, active, onPick }: { counts: Record<Severity, number>; active: Severity | ""; onPick: (s: Severity | "") => void }) {
  const { t } = useI18n();
  return (
    <div className="tiles">
      {SEVERITIES.map((s) => (
        <button key={s} type="button" className={`tile ${active === s ? "on" : ""}`} onClick={() => onPick(active === s ? "" : s)} aria-pressed={active === s}>
          <span className="tile-n">{counts[s] ?? 0}</span>
          <span className="tile-l">
            <span className={`sq bg-${s}`} aria-hidden="true" />
            {t(`sev.${s}`)}
          </span>
        </button>
      ))}
    </div>
  );
}

export function Segmented<T extends string>({ value, options, onChange, label }: { value: T; options: { value: T; label: string }[]; onChange: (v: T) => void; label: string }) {
  return (
    <div className="seg" role="group" aria-label={label}>
      {options.map((o) => (
        <button key={o.value} type="button" className={o.value === value ? "on" : ""} aria-pressed={o.value === value} onClick={() => onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Tabs({ tabs, value, onChange }: { tabs: { id: string; label: string; n?: number }[]; value: string; onChange: (id: string) => void }) {
  return (
    <div className="tabbar" role="tablist">
      {tabs.map((t) => (
        <button key={t.id} type="button" role="tab" aria-selected={t.id === value} className={t.id === value ? "on" : ""} onClick={() => onChange(t.id)}>
          {t.label}
          {t.n !== undefined && <span className="tab-n">{t.n}</span>}
        </button>
      ))}
    </div>
  );
}

function group(fs: Finding[], by: "file" | "rule", noFile: string): [string, Finding[]][] {
  const m = new Map<string, Finding[]>();
  for (const f of fs) {
    const k = by === "file" ? f.file || noFile : f.rule || "–";
    if (!m.has(k)) m.set(k, []);
    m.get(k)!.push(f);
  }
  return [...m.entries()];
}

/** Findings as in ansreview: tiles, search, source filter, grouped by file or rule. */
export function FindingsView({ findings, counts }: { findings: Finding[]; counts: Record<Severity, number> }) {
  const { t } = useI18n();
  const [q, setQ] = useState("");
  const [sev, setSev] = useState<Severity | "">("");
  const [src, setSrc] = useState("");
  const [by, setBy] = useState<"file" | "rule">("file");
  const sources = useMemo(() => [...new Set(findings.map((f) => f.source || ""))].filter(Boolean), [findings]);
  const shown = sortFindings(filterFindings(findings, q, sev).filter((f) => !src || f.source === src));
  const groups = group(shown, by, t("find.no_file"));

  return (
    <div className="findings">
      <SevTiles counts={counts} active={sev} onPick={setSev} />
      {findings.length === 0 ? (
        <p className="empty-state">{t("job.no_findings")}</p>
      ) : (
        <>
          <div className="filters">
            <input type="search" className="search" placeholder={t("find.search")} value={q} onChange={(e) => setQ(e.target.value)} aria-label={t("find.search")} />
            {sources.length > 1 && (
              <Segmented label="source" value={src} onChange={setSrc} options={[{ value: "", label: t("find.all") }, ...sources.map((s) => ({ value: s, label: s }))]} />
            )}
            <Segmented
              label={t("find.by_file")}
              value={by}
              onChange={setBy}
              options={[
                { value: "file", label: t("find.by_file") },
                { value: "rule", label: t("find.by_rule") },
              ]}
            />
          </div>
          {groups.slice(0, 300).map(([key, items]) => (
            <section key={key} className="fgroup">
              <header>
                <span className={by === "file" ? "mono" : "mono strong"}>{key}</span>
                <span className="muted">{t("find.count", { n: items.length })}</span>
              </header>
              {items.map((f, i) => (
                <div key={i} className="frow">
                  <SevLabel sev={f.severity} />
                  <span className="mono muted fline">{by === "file" ? (f.line ? `L${f.line}` : "") : f.file ? `${f.file}${f.line ? ":" + f.line : ""}` : ""}</span>
                  <div className="fbody">
                    <div className="fhead">
                      {by === "file" && <span className="mono">{f.rule}</span>}
                      {f.source && <span className="chip">{f.source}</span>}
                      {f.category && <span className="muted small">{f.category}</span>}
                    </div>
                    <div>
                      {f.title && f.title !== f.message && <strong>{f.title}. </strong>}
                      {f.message}
                    </div>
                    {f.suggestion && <div className="suggestion">→ {f.suggestion}</div>}
                  </div>
                </div>
              ))}
            </section>
          ))}
        </>
      )}
    </div>
  );
}

function List({ items }: { items: string[] }) {
  if (!items.length) return null;
  return (
    <ul>
      {items.map((x, i) => (
        <li key={i}>{x}</li>
      ))}
    </ul>
  );
}

export function PlanView({ plan }: { plan: NonNullable<Result["plan"]> }) {
  const { t } = useI18n();
  return (
    <ol className="plan">
      {plan.steps.map((s: PlanStep, i) => (
        <li key={i} className="card step">
          <h4>
            <span className="step-n">{i + 1}</span>
            {s.title}
            {(SEVERITIES as string[]).includes(s.priority) && <SevLabel sev={s.priority as Severity} />}
          </h4>
          {s.files.length > 0 && <div className="mono small muted">{s.files.join(", ")}</div>}
          {s.why && (
            <p>
              <span className="label">{t("job.step_why")}:</span> {s.why}
            </p>
          )}
          {s.actions.length > 0 && (
            <>
              <div className="label">{t("job.step_actions")}</div>
              <List items={s.actions} />
            </>
          )}
          {s.commands.length > 0 && (
            <>
              <div className="label">{t("job.step_commands")}</div>
              <pre className="code">{s.commands.join("\n")}</pre>
            </>
          )}
          {s.patch && <pre className="code">{s.patch}</pre>}
          {s.verify.length > 0 && (
            <>
              <div className="label">{t("job.step_verify")}</div>
              <List items={s.verify} />
            </>
          )}
        </li>
      ))}
    </ol>
  );
}

export function Drawer({ open, onClose, title, children }: { open: boolean; onClose: () => void; title: string; children: ReactNode }) {
  const { t } = useI18n();
  useEffect(() => {
    if (!open) return;
    const on = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <>
      <div className="scrim" onClick={onClose} />
      <aside className="drawer" role="dialog" aria-modal="true" aria-label={title}>
        <div className="drawer-head">
          <h2>{title}</h2>
          <button className="icon" onClick={onClose} aria-label={t("drawer.close")}>
            ×
          </button>
        </div>
        {children}
      </aside>
    </>
  );
}

/** Calls fn every ms while active is true. */
export function usePoll(fn: () => void, ms: number, active: boolean) {
  const ref = useRef(fn);
  ref.current = fn;
  useEffect(() => {
    if (!active) return;
    const id = window.setInterval(() => ref.current(), ms);
    return () => window.clearInterval(id);
  }, [ms, active]);
}
