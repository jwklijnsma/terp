import { useCallback, useEffect, useState } from "react";
import { api } from "../api";
import { Counts, StatusBadge, usePoll } from "../components";
import { useI18n } from "../i18n";
import type { EnginesResponse, Job, ServerStatus, Stats } from "../types";
import { ago, go, inputLabel, isActive } from "../util";

export function Dashboard({ engines }: { engines: EnginesResponse | null }) {
  const { t, locale } = useI18n();
  const [servers, setServers] = useState<ServerStatus[] | null>(null);
  const [stats, setStats] = useState<Stats | null>(null);
  const [jobs, setJobs] = useState<Job[]>([]);

  const load = useCallback(() => {
    api.stats().then(setStats).catch(() => {});
    api.jobs({ limit: 8 }).then((r) => setJobs(r.jobs)).catch(() => {});
  }, []);
  useEffect(() => {
    load();
    api.servers().then((r) => setServers(r.servers)).catch(() => setServers([]));
  }, [load]);
  usePoll(load, 4000, jobs.some(isActive));

  const title = (id: string) => engines?.engines.find((e) => e.id === id)?.title ?? id;

  return (
    <div className="dashboard">
      <section className="strip">
        <div className="panel servers">
          <h3>{t("dash.servers")}</h3>
          {servers === null && <span className="muted">{t("common.loading")}</span>}
          {servers?.map((s) => (
            <div key={s.name} className="server" title={s.error || s.models.join(", ")}>
              <span className={`dot ${s.up ? "up" : "down"}`} aria-hidden="true" />
              <strong>{s.name}</strong>{" "}
              <span className="muted">{s.up ? t("dash.server_up", { n: s.models.length }) : t("dash.server_down")}</span>
            </div>
          ))}
        </div>
        {stats && (
          <div className="panel">
            <h3>{t("nav.jobs")}</h3>
            <div className="muted">
              {t("dash.queue", { running: stats.queue.running, waiting: stats.queue.waiting, workers: stats.queue.workers })}
            </div>
          </div>
        )}
      </section>

      {engines?.areas.map((area) => {
        const list = engines.engines.filter((e) => e.area === area.id);
        if (!list.length) return null;
        return (
          <section key={area.id} className="area">
            <h2>{area.title}</h2>
            <p className="muted">{area.description}</p>
            <div className="cards">
              {list.map((e) => (
                <button
                  key={e.id}
                  className={`card ${e.enabled ? "" : "disabled"}`}
                  onClick={() => e.enabled && go("new", e.id)}
                  disabled={!e.enabled}
                  title={e.enabled ? `${e.tool} — ${e.project}` : e.reason}
                >
                  <div className="card-title">{e.title}</div>
                  <div className="card-text">{e.description}</div>
                  <div className="card-foot">
                    <span className="mono small muted">{e.tool}</span>
                    {e.uses_llm && <span className="tag">{t("dash.uses_model")}</span>}
                    {!e.enabled && <span className="tag warn">{t("dash.unavailable")}</span>}
                  </div>
                </button>
              ))}
            </div>
          </section>
        );
      })}

      <section>
        <h2>{t("dash.recent")}</h2>
        {jobs.length === 0 ? (
          <p className="muted">{t("dash.no_jobs")}</p>
        ) : (
          <div className="panel list">
            {jobs.map((j) => (
              <a key={j.id} className="row" href={`#/jobs/${j.id}`}>
                <StatusBadge status={j.status} />
                <span className="grow">
                  <strong>{title(j.engine)}</strong> <span className="muted mono small">{inputLabel(j.input)}</span>
                </span>
                <Counts counts={j.result?.counts} />
                <span className="muted small">{ago(t, j.created_at, locale)}</span>
              </a>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
