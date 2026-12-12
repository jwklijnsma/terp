import { useMemo, useState, type FormEvent } from "react";
import { api, ApiError, type CreateJob } from "../api";
import { LANGS, useI18n, type Lang } from "../i18n";
import type { Engine, EnginesResponse, InputKind, JobInput, ServerStatus } from "../types";
import { go, parseNetworks } from "../util";

export function NewJob({ engines, id, maxUploadMb, servers }: { engines: EnginesResponse | null; id: string; maxUploadMb: number; servers: ServerStatus[] }) {
  const { t, lang } = useI18n();
  const engine = engines?.engines.find((e) => e.id === id);
  if (!engines) return <p className="muted">{t("common.loading")}</p>;
  if (!engine) return <p className="alert error">{t("job.not_found")}</p>;
  return <Form key={engine.id} engine={engine} engines={engines} lang={lang} maxUploadMb={maxUploadMb} servers={servers} />;
}

function defaults(e: Engine): Record<string, unknown> {
  return Object.fromEntries(e.options.map((o) => [o.name, o.default]));
}

function Form({ engine, engines, lang, maxUploadMb, servers }: { engine: Engine; engines: EnginesResponse; lang: Lang; maxUploadMb: number; servers: ServerStatus[] }) {
  const { t } = useI18n();
  const kinds = useMemo(() => engine.inputs.filter((k) => k !== "path" || engines.paths_enabled), [engine, engines.paths_enabled]);
  const [kind, setKind] = useState<InputKind>(kinds[0] ?? "none");
  const [options, setOptions] = useState<Record<string, unknown>>(defaults(engine));
  const [reportLang, setReportLang] = useState<Lang>(lang);
  const [server, setServer] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [f, setF] = useState({ url: "", ref: "", path: "", text: "", filename: "", forge: "github", repo: "", number: "", networks: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const pentestMode = engine.id === "pentest" ? String(options.mode ?? "demo") : "";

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
    const job: CreateJob = { engine: engine.id, input, options, lang: reportLang, server };
    setBusy(true);
    try {
      const created = kind === "upload" && file ? await api.upload(job, file) : await api.create(job);
      go("jobs", created.id);
    } catch (err) {
      setError(err instanceof ApiError ? (err.code === "offline" ? t("error.offline") : err.message) : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="newjob" onSubmit={submit}>
      <a className="back" href="#/">
        ← {t("new.back")}
      </a>
      <h1>{t("new.title", { engine: engine.title })}</h1>
      <p className="muted">{engine.description}</p>

      <fieldset className="panel">
        <legend>{t("new.input")}</legend>
        {kinds.length > 1 && (
          <div className="tabs" role="tablist">
            {kinds.map((k) => (
              <button type="button" role="tab" aria-selected={k === kind} key={k} className={k === kind ? "active" : ""} onClick={() => setKind(k)}>
                {t(`kind.${k}`)}
              </button>
            ))}
          </div>
        )}

        {kind === "upload" && (
          <label>
            {t("new.file")}
            <input type="file" required onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
            <span className="hint">{t("new.file_hint", { max: maxUploadMb })}</span>
          </label>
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
              <textarea required rows={12} value={f.text} onChange={set("text")} placeholder={t("new.text_hint")} className="mono" />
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
            <textarea required rows={4} value={f.text} onChange={set("text")} />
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
            <textarea required rows={3} value={f.networks} onChange={set("networks")} placeholder="192.168.1.0/24" className="mono" />
            <span className="hint">{t("new.networks_hint")}</span>
          </label>
        )}
        {kind === "scope" && (
          <label>
            {t("new.scope")}
            <textarea required rows={10} value={f.text} onChange={set("text")} className="mono" placeholder={"in_scope:\n  - 192.168.1.50\nout_of_scope:\n  - 192.168.1.1\n"} />
            <span className="hint">{t("new.scope_hint")}</span>
          </label>
        )}
        {kind === "none" && <p className="muted">{t("new.none")}</p>}
      </fieldset>

      {engine.options.length > 0 && (
        <fieldset className="panel">
          <legend>{t("new.options")}</legend>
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
          </div>
          {engine.id === "greenlight" && Boolean(options.push) && <div className="alert warn">{t("new.push_warning")}</div>}
          {pentestMode === "run" && <div className="alert warn">{t("new.pentest_warning")}</div>}
          {pentestMode !== "" && pentestMode !== "demo" && !engines.pentest_enabled && <div className="alert error">{t("new.pentest_off")}</div>}
        </fieldset>
      )}

      <fieldset className="panel">
        <div className="grid2">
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
                    {s.name} {s.up ? "" : `(${t("dash.server_down")})`}
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>
      </fieldset>

      {error && <div className="alert error">{error}</div>}
      <button className="primary big" disabled={busy}>
        {busy ? t("new.submitting") : t("new.submit")}
      </button>
    </form>
  );
}
