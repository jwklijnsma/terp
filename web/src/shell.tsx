import { useState } from "react";
import { api } from "./api";
import { Dot, Drawer, Logo, SevBar, StatusBadge, usePoll } from "./components";
import { isLang, LANGS, useI18n } from "./i18n";
import type { Engine, EnginesResponse, Info, Job, ServerStatus } from "./types";
import { ago, duration, inputLabel, isActive } from "./util";

export function Topbar({ info, servers, jobs, onJobs, onSignOut }: { info: Info; servers: ServerStatus[]; jobs: Job[]; onJobs: () => void; onSignOut?: () => void }) {
  const { t, lang, setLang } = useI18n();
  const running = jobs.filter((j) => j.status === "running").length;
  return (
    <header className="topbar">
      <a className="brand" href="#/">
        <Logo />
        <span className="brand-name">terp</span>
        <span className="mono muted version">{info.version.startsWith("v") || info.version === "dev" ? info.version : `v${info.version}`}</span>
      </a>
      <div className="spacer" />
      <div className="pills">
        {servers.map((s) => (
          <span key={s.name} className="pill" title={s.up ? s.models.join(", ") : s.error}>
            <Dot ok={s.up} />
            {s.name} <span className="muted">· {s.up ? t("top.models", { n: s.models.length }) : t("top.down")}</span>
          </span>
        ))}
        <button className={`pill ${running ? "active" : ""}`} onClick={onJobs}>
          <Dot ok busy={running > 0} />
          {running ? t("top.running", { n: running }) : t("top.jobs")}
        </button>
        <select className="pill" value={lang} onChange={(e) => isLang(e.target.value) && setLang(e.target.value)} aria-label={t("nav.language")}>
          {LANGS.map((l) => (
            <option key={l.code} value={l.code}>
              {l.code.toUpperCase()} · {l.name}
            </option>
          ))}
        </select>
        {info.user && (
          <span className="pill ghost" title={t("nav.sso_user")}>
            {info.user}
          </span>
        )}
        {onSignOut && (
          <button className="pill ghost" onClick={onSignOut}>
            {t("nav.signout")}
          </button>
        )}
      </div>
    </header>
  );
}

export function Sidebar({ engines, jobs, current }: { engines: EnginesResponse | null; jobs: Job[]; current: string }) {
  const { t, locale } = useI18n();
  const [q, setQ] = useState("");
  const match = (e: Engine) => !q || `${e.title} ${e.tool} ${e.area_title}`.toLowerCase().includes(q.toLowerCase());
  return (
    <nav className="sidebar" aria-label="engines">
      <a className={`side-item top ${current === "" ? "on" : ""}`} href="#/">
        {t("nav.overview")}
      </a>
      <a className={`side-item top ${current === "settings" ? "on" : ""}`} href="#/settings">
        {t("nav.settings")}
      </a>
      <input type="search" className="side-filter" placeholder={t("side.filter")} value={q} onChange={(e) => setQ(e.target.value)} aria-label={t("side.filter")} />
      {engines?.areas.map((a) => {
        const list = engines.engines.filter((e) => e.area === a.id && match(e));
        if (!list.length) return null;
        return (
          <div key={a.id} className="side-group">
            <div className="side-head">{a.title}</div>
            {list.map((e) => {
              const runs = jobs.filter((j) => j.engine === e.id);
              const last = runs.find((j) => j.status === "done") ?? runs[0];
              const active = runs.some(isActive);
              return (
                <a key={e.id} href={`#/e/${e.id}`} className={`side-item ${current === e.id ? "on" : ""} ${e.enabled ? "" : "off"}`} title={e.enabled ? e.description : e.reason}>
                  <span className="side-title">
                    {e.title} {active && <Dot ok busy />}
                  </span>
                  <span className="side-sub">
                    {e.tool} · {runs.length ? `${t("side.runs", { n: runs.length })} · ${ago(t, runs[0].created_at, locale)}` : e.enabled ? t("side.no_runs") : t("dash.unavailable")}
                  </span>
                  {last?.result && <SevBar counts={last.result.counts} />}
                </a>
              );
            })}
          </div>
        );
      })}
    </nav>
  );
}

function JobCard({ job, title, onChanged }: { job: Job; title: string; onChanged: () => void }) {
  const { t, locale } = useI18n();
  const [log, setLog] = useState<string | null>(null);
  const loadLog = () => api.log(job.id).then(setLog).catch(() => setLog(""));
  usePoll(loadLog, 2000, log !== null && isActive(job));
  return (
    <div className={`jobcard ${isActive(job) ? "live" : ""}`}>
      <div className="jobcard-head">
        <div>
          <a href={`#/e/${job.engine}/${job.id}`} className="strong">
            {title}
          </a>{" "}
          <span className="mono small">{inputLabel(job.input)}</span>
          <div className="muted small">
            <StatusBadge status={job.status} /> {job.error ? job.error.slice(0, 90) : job.result?.summary ?? ""} · {duration(t, job.started_at, job.finished_at)} · {ago(t, job.created_at, locale)}
          </div>
        </div>
        <div className="row-actions">
          {isActive(job) && (
            <button className="danger-text" onClick={() => api.cancel(job.id).then(onChanged).catch(() => {})}>
              {t("job.cancel")}
            </button>
          )}
          <button onClick={() => (log === null ? loadLog() : setLog(null))}>{log === null ? t("job.show_log") : t("job.hide_log")}</button>
        </div>
      </div>
      {log !== null && <pre className="log">{log || t("job.log_empty")}</pre>}
    </div>
  );
}

export function JobsDrawer({ open, onClose, jobs, engines, onChanged }: { open: boolean; onClose: () => void; jobs: Job[]; engines: EnginesResponse | null; onChanged: () => void }) {
  const { t } = useI18n();
  const title = (id: string) => engines?.engines.find((e) => e.id === id)?.title ?? id;
  const live = jobs.filter(isActive);
  const done = jobs.filter((j) => !isActive(j)).slice(0, 30);
  return (
    <Drawer open={open} onClose={onClose} title={t("drawer.title")}>
      <p className="muted">{t("drawer.help")}</p>
      {jobs.length === 0 && <p className="empty-state">{t("drawer.none")}</p>}
      {live.length > 0 && <div className="side-head">{t("drawer.running")}</div>}
      {live.map((j) => (
        <JobCard key={j.id} job={j} title={title(j.engine)} onChanged={onChanged} />
      ))}
      {done.length > 0 && <div className="side-head">{t("drawer.finished")}</div>}
      {done.map((j) => (
        <JobCard key={j.id} job={j} title={title(j.engine)} onChanged={onChanged} />
      ))}
    </Drawer>
  );
}
