import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, download } from "../api";
import { Counts, FindingsTable, PlanView, StatusBadge, usePoll } from "../components";
import { useI18n } from "../i18n";
import type { EnginesResponse, Job } from "../types";
import { duration, go, inputLabel, isActive } from "../util";

export function JobDetail({ id, engines }: { id: string; engines: EnginesResponse | null }) {
  const { t, locale } = useI18n();
  const [job, setJob] = useState<Job | null>(null);
  const [missing, setMissing] = useState(false);
  const [log, setLog] = useState("");
  const [showLog, setShowLog] = useState(false);
  const [error, setError] = useState("");
  const logRef = useRef<HTMLPreElement>(null);

  const load = useCallback(() => {
    api
      .job(id)
      .then(setJob)
      .catch((e) => e instanceof ApiError && e.status === 404 && setMissing(true));
  }, [id]);
  const loadLog = useCallback(() => {
    api.log(id).then(setLog).catch(() => {});
  }, [id]);

  useEffect(load, [load]);
  const active = job ? isActive(job) : false;
  usePoll(load, 2000, active);
  usePoll(loadLog, 2000, active && showLog);
  useEffect(() => {
    if (showLog) loadLog();
  }, [showLog, loadLog, job?.status]);
  useEffect(() => {
    if (logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight;
  }, [log]);

  if (missing) return <p className="alert error">{t("job.not_found")}</p>;
  if (!job) return <p className="muted">{t("common.loading")}</p>;

  const engine = engines?.engines.find((e) => e.id === job.engine);
  const r = job.result;

  async function act(fn: () => Promise<unknown>) {
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  return (
    <div className="job">
      <a className="back" href="#/jobs">
        ← {t("jobs.title")}
      </a>
      <div className="job-head">
        <div>
          <h1>
            {engine?.title ?? job.engine} <StatusBadge status={job.status} />
          </h1>
          <div className="mono small muted">{inputLabel(job.input)}</div>
        </div>
        <div className="actions">
          {active && (
            <button onClick={() => act(() => api.cancel(job.id).then(load))}>{t("job.cancel")}</button>
          )}
          {!active && engine?.enabled && <button onClick={() => go("new", job.engine)}>{t("job.again")}</button>}
          {!active && (
            <button
              className="danger"
              onClick={() => window.confirm(t("job.delete_confirm")) && act(() => api.remove(job.id).then(() => go("jobs")))}
            >
              {t("job.delete")}
            </button>
          )}
        </div>
      </div>

      <dl className="facts">
        <div>
          <dt>{t("jobs.created")}</dt>
          <dd>{new Date(job.created_at).toLocaleString(locale)}</dd>
        </div>
        <div>
          <dt>{t("jobs.duration")}</dt>
          <dd>{duration(t, job.started_at, job.finished_at)}</dd>
        </div>
        {job.server && (
          <div>
            <dt>{t("job.server")}</dt>
            <dd>{job.server}</dd>
          </div>
        )}
        <div>
          <dt>{t("job.language")}</dt>
          <dd>{job.lang}</dd>
        </div>
      </dl>

      {error && <div className="alert error">{error}</div>}
      {job.status === "queued" && <div className="alert info">{t("job.waiting")}</div>}
      {job.status === "running" && <div className="alert info">{t("job.running")}</div>}
      {job.error && (
        <div className="alert error">
          <strong>{t("job.error")}:</strong> {job.error}
        </div>
      )}

      {r && (
        <>
          <section className="panel">
            <h3>{t("job.summary")}</h3>
            <p>{r.summary}</p>
            <Counts counts={r.counts} />
          </section>

          {r.answer && (
            <section className="panel">
              <h3>{t("job.answer")}</h3>
              <div className="answer">{r.answer}</div>
              {Array.isArray(r.sources) && r.sources.length > 0 && (
                <details>
                  <summary>
                    {t("job.sources")} ({r.sources.length})
                  </summary>
                  <pre className="code small">{JSON.stringify(r.sources, null, 2)}</pre>
                </details>
              )}
            </section>
          )}

          {r.plan && r.plan.steps.length > 0 && (
            <section className="panel">
              <h3>{t("job.plan")}</h3>
              <PlanView plan={r.plan} />
            </section>
          )}

          {(r.findings.length > 0 || (!r.answer && !r.plan)) && (
            <section className="panel">
              <h3>{t("job.findings")}</h3>
              <FindingsTable findings={r.findings} />
            </section>
          )}

          {r.artifacts.length > 0 && (
            <section className="panel">
              <h3>{t("job.reports")}</h3>
              <ul className="artifacts">
                {r.artifacts.map((a) => (
                  <li key={a}>
                    <button className="link" onClick={() => act(() => download(job.id, a))}>
                      ⤓ {a}
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )}

          {r.metrics && Object.keys(r.metrics).length > 0 && (
            <details className="panel">
              <summary>{t("job.details")}</summary>
              <pre className="code small">{JSON.stringify(r.metrics, null, 2)}</pre>
            </details>
          )}
        </>
      )}

      <details className="panel" open={showLog} onToggle={(e) => setShowLog((e.target as HTMLDetailsElement).open)}>
        <summary>{t("job.log")}</summary>
        <pre className="log" ref={logRef}>
          {log || t("job.log_empty")}
        </pre>
      </details>
    </div>
  );
}
