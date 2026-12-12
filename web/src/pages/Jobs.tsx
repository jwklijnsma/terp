import { useCallback, useEffect, useState } from "react";
import { api } from "../api";
import { Counts, StatusBadge, usePoll } from "../components";
import { useI18n } from "../i18n";
import type { EnginesResponse, Job, Status } from "../types";
import { ago, duration, inputLabel, isActive } from "../util";

const STATUSES: Status[] = ["queued", "running", "done", "failed", "cancelled"];

export function Jobs({ engines }: { engines: EnginesResponse | null }) {
  const { t, locale } = useI18n();
  const [jobs, setJobs] = useState<Job[] | null>(null);
  const [engine, setEngine] = useState("");
  const [status, setStatus] = useState("");

  const load = useCallback(() => {
    api.jobs({ engine, status, limit: 200 }).then((r) => setJobs(r.jobs)).catch(() => setJobs([]));
  }, [engine, status]);
  useEffect(load, [load]);
  usePoll(load, 3000, (jobs ?? []).some(isActive));

  const title = (id: string) => engines?.engines.find((e) => e.id === id)?.title ?? id;

  return (
    <div>
      <h1>{t("jobs.title")}</h1>
      <div className="toolbar">
        <select value={engine} onChange={(e) => setEngine(e.target.value)} aria-label={t("jobs.engine")}>
          <option value="">{t("jobs.all_engines")}</option>
          {engines?.engines.map((e) => (
            <option key={e.id} value={e.id}>
              {e.title}
            </option>
          ))}
        </select>
        <select value={status} onChange={(e) => setStatus(e.target.value)} aria-label={t("jobs.status")}>
          <option value="">{t("jobs.all_status")}</option>
          {STATUSES.map((s) => (
            <option key={s} value={s}>
              {t(`status.${s}`)}
            </option>
          ))}
        </select>
      </div>
      {jobs === null ? (
        <p className="muted">{t("common.loading")}</p>
      ) : jobs.length === 0 ? (
        <p className="muted">{t("jobs.empty")}</p>
      ) : (
        <div className="table-wrap panel">
          <table>
            <thead>
              <tr>
                <th>{t("jobs.status")}</th>
                <th>{t("jobs.engine")}</th>
                <th>{t("jobs.input")}</th>
                <th>{t("jobs.result")}</th>
                <th>{t("jobs.created")}</th>
                <th>{t("jobs.duration")}</th>
              </tr>
            </thead>
            <tbody>
              {jobs.map((j) => (
                <tr key={j.id} className="clickable" onClick={() => (window.location.hash = `#/jobs/${j.id}`)}>
                  <td>
                    <StatusBadge status={j.status} />
                  </td>
                  <td>
                    <a href={`#/jobs/${j.id}`}>{title(j.engine)}</a>
                  </td>
                  <td className="mono small">{inputLabel(j.input)}</td>
                  <td>
                    <Counts counts={j.result?.counts} /> <span className="small muted">{j.error ? j.error.slice(0, 80) : j.result?.summary}</span>
                  </td>
                  <td className="small">{ago(t, j.created_at, locale)}</td>
                  <td className="small">{duration(t, j.started_at, j.finished_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
