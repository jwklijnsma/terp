import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent, type FormEvent } from "react";
import { api, ApiError, download, type CreateJob } from "../api";
import { Dot, FindingsView, PlanView, StatusBadge, Tabs, usePoll } from "../components";
import { LANGS, useI18n, type Lang } from "../i18n";
import type { Engine, EnginesResponse, InputKind, Job, JobInput, ServerStatus } from "../types";
import { ago, duration, go, inputLabel, isActive, parseNetworks } from "../util";

type Props = {
  engines: EnginesResponse;
  engine: Engine;
  jobId?: string;
  runs: Job[];
  servers: ServerStatus[];
  maxUploadMb: number;
  onStarted: () => void;
};

export function EnginePage(p: Props) {
  // key: a new engine gets a fresh form
  return <EngineInner key={p.engine.id} {...p} />;
}

function EngineInner({ engines, engine, jobId, runs, servers, maxUploadMb, onStarted }: Props) {
  const { t, lang } = useI18n();
  const selected = jobId ?? runs[0]?.id;
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>{engine.title}</h1>
          <div className="meta">
            <span className="mono">{engine.tool}</span>
            <a className="mono muted" href={`https://github.com/${engine.project}`} target="_blank" rel="noreferrer">
              {engine.project}
            </a>
            {engine.uses_llm && <span className="chip accent">{t("dash.uses_model")}</span>}
          </div>
          <p className="muted">{engine.description}</p>
        </div>
        <div className="head-actions">
          <button className="primary" type="submit" form="runform" disabled={!engine.enabled}>
            {t("eng.run")}
          </button>
        </div>
      </div>
      {!engine.enabled && <div className="alert warn">{engine.reason}</div>}

      <RunForm engines={engines} engine={engine} lang={lang} servers={servers} maxUploadMb={maxUploadMb} onStarted={onStarted} />

      {runs.length === 0 ? (
        <p className="empty-state">{t("eng.never")}</p>
      ) : (
        <>
          <div className="runs">
            <span className="side-head">{t("eng.history")}</span>
            {runs.slice(0, 12).map((r) => (
              <a key={r.id} href={`#/e/${engine.id}/${r.id}`} className={`run-chip ${r.id === selected ? "on" : ""}`} title={inputLabel(r.input)}>
                <Dot ok={r.status === "done"} busy={isActive(r)} /> {inputLabel(r.input).slice(0, 28) || r.id.slice(0, 6)}
              </a>
            ))}
          </div>
          {selected && <JobView key={selected} id={selected} />}
        </>
      )}
    </div>
  );
}

function defaults(e: Engine): Record<string, unknown> {
  return Object.fromEntries(e.options.map((o) => [o.name, o.default]));
}

function RunForm({ engines, engine, lang, servers, maxUploadMb, onStarted }: { engines: EnginesResponse; engine: Engine; lang: Lang; servers: ServerStatus[]; maxUploadMb: number; onStarted: () => void }) {
  const { t } = useI18n();
  const kinds = useMemo(() => engine.inputs.filter((k) => k !== "path" || engines.paths_enabled), [engine, engines.paths_enabled]);
  const [kind, setKind] = useState<InputKind>(kinds[0] ?? "none");
  const [options, setOptions] = useState<Record<string, unknown>>(defaults(engine));
  const [reportLang, setReportLang] = useState<Lang>(lang);
  const [server, setServer] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [drag, setDrag] = useState(false);
  const [f, setF] = useState({ url: "", ref: "", path: "", text: "", filename: "", forge: "github", repo: "", number: "", networks: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => setReportLang(lang), [lang]);
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const pentestMode = engine.id === "pentest" ? String(options.mode ?? "demo") : "";

  function onDrop(e: DragEvent) {
    e.preventDefault();
    setDrag(false);
    const dropped = e.dataTransfer.files?.[0];
    if (dropped && kinds.includes("upload")) {
      setKind("upload");
      setFile(dropped);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const input: JobInput = { kind };
    if (kind === "git") Object.assign(input, { url: f.url.trim(), ref: f.ref.trim() });
    if (kind === "path") input.path = f.path.trim();
    if (kind === "text") Object.assign(input, { text: f.text, filename: f.filename.trim() });
    if (kind === "question" || kind === "scope") input.text = f.text;
    if (kind === "pr") Object.assign(input, { forge: f.forge, repo: f.repo.trim(), number: Number(f.number) });
    if (kind === "networks") input.networks = parseNetworks(f.networks);
    if (kind === "upload" && !file) {
      setError(t("new.file"));
      return;
    }
    const job: CreateJob = { engine: engine.id, input, options, lang: reportLang, server };
    setBusy(true);
    try {
      const created = kind === "upload" && file ? await api.upload(job, file) : await api.create(job);
      onStarted();
      go("e", engine.id, created.id);
    } catch (err) {
      setError(err instanceof ApiError ? (err.code === "offline" ? t("error.offline") : err.message) : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form id="runform" className={`card runform ${drag ? "drag" : ""}`} onSubmit={submit} onDragOver={(e) => (e.preventDefault(), setDrag(true))} onDragLeave={() => setDrag(false)} onDrop={onDrop}>
      {kinds.length > 1 && (
        <div className="seg" role="tablist" aria-label={t("new.input")}>
          {kinds.map((k) => (
            <button type="button" role="tab" aria-selected={k === kind} key={k} className={k === kind ? "on" : ""} onClick={() => setKind(k)}>
              {t(`kind.${k}`)}
            </button>
          ))}
        </div>
      )}

      <div className="input-area">
        {kind === "upload" && (
          <div className="dropzone">
            <input ref={fileRef} type="file" hidden onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
            <button type="button" className="primary wide" onClick={() => fileRef.current?.click()}>
              {t("new.file")}
            </button>
            <span className="muted small">{file ? t("eng.chosen", { name: file.name }) : t("eng.drop", { max: maxUploadMb })}</span>
          </div>
        )}
        {kind === "git" && (
          <div className="grid2">
            <label>
              {t("new.git_url")}
              <input type="url" required pattern="https://.+" placeholder="https://git.example.com/group/project.git" value={f.url} onChange={set("url")} />
            </label>
            <label>
              {t("new.git_ref")}
              <input value={f.ref} onChange={set("ref")} placeholder="main" />
            </label>
          </div>
        )}
        {kind === "path" && (
          <label>
            {t("new.path")}
            <input required value={f.path} onChange={set("path")} placeholder="infra/ansible" />
            <span className="hint">{t("new.path_hint")}</span>
          </label>
        )}
        {kind === "text" && (
          <>
            <label>
              {t("new.text")}
              <textarea required rows={8} value={f.text} onChange={set("text")} placeholder={t("new.text_hint")} className="mono" />
            </label>
            <label>
              {t("new.text_name")}
              <input value={f.filename} onChange={set("filename")} placeholder="app.log" />
            </label>
          </>
        )}
        {kind === "question" && (
          <label>
            {t("new.question")}
            <textarea required rows={3} value={f.text} onChange={set("text")} />
          </label>
        )}
        {kind === "pr" && (
          <div className="grid3">
            <label>
              {t("new.forge")}
              <select value={f.forge} onChange={set("forge")}>
                <option value="github">GitHub</option>
                <option value="gitlab">GitLab</option>
              </select>
            </label>
            <label>
              {t("new.repo")}
              <input required value={f.repo} onChange={set("repo")} placeholder={t("new.repo_hint")} />
            </label>
            <label>
              {t("new.number")}
              <input required type="number" min={1} value={f.number} onChange={set("number")} />
            </label>
          </div>
        )}
        {kind === "networks" && (
          <label>
            {t("new.networks")}
            <textarea required rows={2} value={f.networks} onChange={set("networks")} placeholder="192.168.1.0/24" className="mono" />
            <span className="hint">{t("new.networks_hint")}</span>
          </label>
        )}
        {kind === "scope" && (
          <label>
            {t("new.scope")}
            <textarea required rows={8} value={f.text} onChange={set("text")} className="mono" placeholder={"in_scope:\n  - 192.168.1.50\nout_of_scope:\n  - 192.168.1.1\n"} />
            <span className="hint">{t("new.scope_hint")}</span>
          </label>
        )}
        {kind === "none" && <p className="muted">{t("new.none")}</p>}
      </div>

      <details className="options-box">
        <summary>
          <strong>{t("new.options")}</strong>
          <span className="muted small"> · {LANGS.find((l) => l.code === reportLang)?.name}</span>
        </summary>
        <div className="options">
          {engine.options.map((o) =>
            o.type === "bool" ? (
              <label key={o.name} className="check">
                <input type="checkbox" checked={Boolean(options[o.name])} onChange={(e) => setOptions({ ...options, [o.name]: e.target.checked })} />
                {o.label}
              </label>
            ) : o.type === "choice" ? (
              <label key={o.name}>
                {o.label}
                <select value={String(options[o.name] ?? "")} onChange={(e) => setOptions({ ...options, [o.name]: e.target.value })}>
                  {o.choices?.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <label key={o.name}>
                {o.label}
                <input value={String(options[o.name] ?? "")} onChange={(e) => setOptions({ ...options, [o.name]: e.target.value })} />
              </label>
            ),
          )}
          <label>
            {t("new.lang")}
            <select value={reportLang} onChange={(e) => setReportLang(e.target.value as Lang)}>
              {LANGS.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.name}
                </option>
              ))}
            </select>
          </label>
          {engine.uses_llm && servers.length > 1 && (
            <label>
              {t("new.server")}
              <select value={server} onChange={(e) => setServer(e.target.value)}>
                <option value="">{t("new.server_auto")}</option>
                {servers.map((s) => (
                  <option key={s.name} value={s.name} disabled={!s.up}>
                    {s.name} {s.up ? "" : `(${t("top.down")})`}
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>
      </details>

      {engine.id === "greenlight" && Boolean(options.push) && <div className="alert warn">{t("new.push_warning")}</div>}
      {pentestMode === "run" && <div className="alert warn">{t("new.pentest_warning")}</div>}
      {pentestMode !== "" && pentestMode !== "demo" && !engines.pentest_enabled && <div className="alert error">{t("new.pentest_off")}</div>}
      {error && <div className="alert error">{error}</div>}
      {busy && <div className="muted small">{t("new.submitting")}</div>}
    </form>
  );
}

function JobView({ id }: { id: string }) {
  const { t, locale } = useI18n();
  const [job, setJob] = useState<Job | null>(null);
  const [missing, setMissing] = useState(false);
  const [tab, setTab] = useState("");
  const [log, setLog] = useState("");
  const [err, setErr] = useState("");
  const logRef = useRef<HTMLPreElement>(null);

  const load = useCallback(() => {
    api
      .job(id)
      .then(setJob)
      .catch((e) => e instanceof ApiError && e.status === 404 && setMissing(true));
  }, [id]);
  useEffect(load, [load]);
  const active = job ? isActive(job) : false;
  usePoll(load, 2000, active);
  const loadLog = useCallback(() => api.log(id).then(setLog).catch(() => {}), [id]);
  usePoll(loadLog, 2000, active && tab === "log");
  useEffect(() => {
    if (tab === "log") loadLog();
  }, [tab, loadLog, job?.status]);
  useEffect(() => {
    if (logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight;
  }, [log]);

  if (missing) return <p className="alert error">{t("job.not_found")}</p>;
  if (!job) return <p className="muted">{t("common.loading")}</p>;
  const r = job.result;

  const tabs: { id: string; label: string; n?: number }[] = [];
  if (r?.answer) tabs.push({ id: "answer", label: t("tab.answer") });
  if (r?.plan && r.plan.steps.length) tabs.push({ id: "plan", label: t("tab.plan"), n: r.plan.steps.length });
  if (r) tabs.push({ id: "findings", label: t("tab.findings"), n: r.findings.length });
  if (r?.artifacts.length) tabs.push({ id: "downloads", label: t("tab.downloads"), n: r.artifacts.length });
  if (r?.metrics && Object.keys(r.metrics).length) tabs.push({ id: "details", label: t("tab.details") });
  tabs.push({ id: "log", label: t("job.log") });
  const current = tabs.some((x) => x.id === tab) ? tab : tabs[0].id;

  const act = async (fn: () => Promise<unknown>) => {
    setErr("");
    try {
      await fn();
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  };

  return (
    <>
      <div className={`card status-card s-${job.status}`}>
        <div className="status-line">
          <Dot ok={job.status === "done"} busy={active} />
          <strong>{inputLabel(job.input) || job.engine}</strong>
          <StatusBadge status={job.status} />
          <span className="muted">
            {duration(t, job.started_at, job.finished_at)} · {ago(t, job.created_at, locale)}
            {job.server ? ` · ${job.server}` : ""} · {job.lang}
          </span>
          <span className="spacer" />
          {active && (
            <button className="danger-text" onClick={() => act(() => api.cancel(job.id).then(load))}>
              {t("job.cancel")}
            </button>
          )}
          {!active && (
            <button className="danger-text" onClick={() => window.confirm(t("job.delete_confirm")) && act(() => api.remove(job.id).then(() => go("e", job.engine)))}>
              {t("job.delete")}
            </button>
          )}
        </div>
        {active && <div className="progress" aria-hidden="true" />}
        {job.status === "queued" && <div className="muted small">{t("job.waiting")}</div>}
        {job.error && (
          <div className="alert error">
            <strong>{t("job.error")}:</strong> {job.error}
          </div>
        )}
        {r && <div className="summary">{r.summary}</div>}
        {r && r.artifacts.length > 0 && (
          <div className="dl-row">
            {r.artifacts.slice(0, 4).map((a) => (
              <button key={a} className="dl" onClick={() => act(() => download(job.id, a))}>
                ↓ {a.split("/").pop()}
              </button>
            ))}
          </div>
        )}
        {err && <div className="alert error">{err}</div>}
      </div>

      <Tabs tabs={tabs} value={current} onChange={setTab} />
      <div className="tabpanel">
        {current === "answer" && r?.answer && (
          <div className="card">
            <div className="answer">{r.answer}</div>
            {Array.isArray(r.sources) && r.sources.length > 0 && (
              <details>
                <summary>
                  {t("job.sources")} ({r.sources.length})
                </summary>
                <pre className="code small">{JSON.stringify(r.sources, null, 2)}</pre>
              </details>
            )}
          </div>
        )}
        {current === "plan" && r?.plan && <PlanView plan={r.plan} />}
        {current === "findings" && r && <FindingsView findings={r.findings} counts={r.counts} />}
        {current === "downloads" && r && (
          <div className="card dl-list">
            {r.artifacts.map((a) => (
              <button key={a} className="dl" onClick={() => act(() => download(job.id, a))}>
                ↓ <span className="mono">{a}</span>
              </button>
            ))}
          </div>
        )}
        {current === "details" && r?.metrics && <pre className="code">{JSON.stringify(r.metrics, null, 2)}</pre>}
        {current === "log" && (
          <pre className="log tall" ref={logRef}>
            {log || t("job.log_empty")}
          </pre>
        )}
      </div>
    </>
  );
}
