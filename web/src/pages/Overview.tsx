import { Counts, SevBar, StatusBadge } from "../components";
import { useI18n } from "../i18n";
import type { EnginesResponse, Job, ServerStatus } from "../types";
import { ago, inputLabel } from "../util";

export function Overview({ engines, jobs, servers }: { engines: EnginesResponse | null; jobs: Job[]; servers: ServerStatus[] }) {
  const { t, locale } = useI18n();
  const count = (s: Job["status"]) => jobs.filter((j) => j.status === s).length;
  const ready = engines?.engines.filter((e) => e.enabled).length ?? 0;
  const title = (id: string) => engines?.engines.find((e) => e.id === id)?.title ?? id;
  const stats = [
    { label: t("ov.running"), n: count("running") + count("queued"), sub: `${t("status.running")} ${count("running")} · ${t("status.queued")} ${count("queued")}` },
    { label: t("ov.done"), n: count("done"), sub: "" },
    { label: t("ov.failed"), n: count("failed"), sub: "", bad: count("failed") > 0 },
    { label: t("ov.servers"), n: servers.filter((s) => s.up).length, sub: t("ov.of", { n: servers.length }) },
    { label: t("ov.engines"), n: ready, sub: t("ov.of", { n: engines?.engines.length ?? 0 }) },
  ];

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>{t("nav.overview")}</h1>
          <p className="muted">{t("app.tagline")}</p>
        </div>
      </div>

      <div className="stats">
        {stats.map((s) => (
          <div key={s.label} className="stat card">
            <div className="stat-label">{s.label}</div>
            <div className={`stat-n ${s.bad ? "fg-critical" : ""}`}>{s.n}</div>
            {s.sub && <div className="muted small">{s.sub}</div>}
          </div>
        ))}
      </div>

      {engines?.areas.map((area) => {
        const list = engines.engines.filter((e) => e.area === area.id);
        return (
          <section key={area.id} className="area">
            <h2>{area.title}</h2>
            <p className="muted">{area.description}</p>
            <div className="cards">
              {list.map((e) => {
                const last = jobs.find((j) => j.engine === e.id && j.result);
                return (
                  <a key={e.id} className={`card engine ${e.enabled ? "" : "off"}`} href={`#/e/${e.id}`} title={e.enabled ? `${e.tool} — ${e.project}` : e.reason}>
                    <div className="card-title">{e.title}</div>
                    <div className="muted small">{e.description}</div>
                    <div className="card-foot">
                      <span className="mono small muted">{e.tool}</span>
                      {e.uses_llm && <span className="chip accent">{t("dash.uses_model")}</span>}
                      {!e.enabled && <span className="chip warn">{t("dash.unavailable")}</span>}
                    </div>
                    {last?.result && <SevBar counts={last.result.counts} />}
                  </a>
                );
              })}
            </div>
          </section>
        );
      })}

      <section className="area">
        <h2>{t("dash.recent")}</h2>
        {jobs.length === 0 ? (
          <p className="empty-state">{t("dash.no_jobs")}</p>
        ) : (
          <div className="card list">
            {jobs.slice(0, 10).map((j) => (
              <a key={j.id} className="list-row" href={`#/e/${j.engine}/${j.id}`}>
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
