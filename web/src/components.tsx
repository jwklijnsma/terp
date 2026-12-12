import { useEffect, useRef, useState } from "react";
import { useI18n } from "./i18n";
import type { Finding, PlanStep, Result, Severity, Status } from "./types";
import { SEVERITIES } from "./types";
import { filterFindings, sortFindings, where } from "./util";

/** A terp: a raised mound with a farmhouse on top, safe above the water. */
export function Logo({ size = 28 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true" className="logo">
      <path d="M2 27 Q16 12 30 27 Z" fill="var(--accent)" />
      <path d="M12 19 L16 15.5 L20 19 L20 22.5 L12 22.5 Z" fill="var(--panel)" />
      <path d="M0 28.5 Q4 27 8 28.5 T16 28.5 T24 28.5 T32 28.5" stroke="var(--water)" strokeWidth="1.6" fill="none" />
    </svg>
  );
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

export function SevBadge({ sev }: { sev: Severity }) {
  const { t } = useI18n();
  return <span className={`sev sev-${sev}`}>{t(`sev.${sev}`)}</span>;
}

export function Counts({ counts }: { counts?: Partial<Record<Severity, number>> }) {
  if (!counts) return null;
  const shown = SEVERITIES.filter((s) => (counts[s] ?? 0) > 0);
  if (!shown.length) return <span className="muted">0</span>;
  return (
    <span className="counts">
      {shown.map((s) => (
        <span key={s} className={`count sev-${s}`} title={s}>
          {counts[s]}
        </span>
      ))}
    </span>
  );
}

export function FindingsTable({ findings }: { findings: Finding[] }) {
  const { t } = useI18n();
  const [q, setQ] = useState("");
  const [sev, setSev] = useState<Severity | "">("");
  if (!findings.length) return <p className="muted">{t("job.no_findings")}</p>;
  const shown = sortFindings(filterFindings(findings, q, sev));
  return (
    <div>
      <div className="toolbar">
        <input type="search" placeholder={t("job.filter")} value={q} onChange={(e) => setQ(e.target.value)} aria-label={t("job.filter")} />
        <select value={sev} onChange={(e) => setSev(e.target.value as Severity | "")} aria-label={t("col.severity")}>
          <option value="">{t("job.all_severities")}</option>
          {SEVERITIES.map((s) => (
            <option key={s} value={s}>
              {t(`sev.${s}`)}
            </option>
          ))}
        </select>
        <span className="muted">
          {shown.length} / {findings.length}
        </span>
      </div>
      <div className="table-wrap">
        <table className="findings">
          <thead>
            <tr>
              <th>{t("col.severity")}</th>
              <th>{t("col.rule")}</th>
              <th>{t("col.message")}</th>
              <th>{t("col.where")}</th>
            </tr>
          </thead>
          <tbody>
            {shown.slice(0, 1000).map((f, i) => (
              <tr key={i}>
                <td>
                  <SevBadge sev={f.severity} />
                </td>
                <td className="mono">{f.rule}</td>
                <td>
                  {f.title && f.title !== f.message && <strong>{f.title}. </strong>}
                  {f.message}
                  {f.suggestion && <div className="suggestion">→ {f.suggestion}</div>}
                  {f.category && <div className="muted small">{f.category}</div>}
                </td>
                <td className="mono small">{where(f)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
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
        <li key={i} className="step">
          <h4>
            {s.priority && <SevBadge sev={(SEVERITIES as string[]).includes(s.priority) ? (s.priority as Severity) : "info"} />} {s.title}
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

/** Calls fn now and every ms while active is true. */
export function usePoll(fn: () => void, ms: number, active: boolean) {
  const ref = useRef(fn);
  ref.current = fn;
  useEffect(() => {
    if (!active) return;
    const id = window.setInterval(() => ref.current(), ms);
    return () => window.clearInterval(id);
  }, [ms, active]);
}
