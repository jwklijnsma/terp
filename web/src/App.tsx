import { useCallback, useEffect, useState } from "react";
import { api, getToken, setApiLang, setToken, setUnauthorizedHandler } from "./api";
import { Logo } from "./components";
import { isLang, LANGS, useI18n } from "./i18n";
import { Dashboard } from "./pages/Dashboard";
import { JobDetail } from "./pages/JobDetail";
import { Jobs } from "./pages/Jobs";
import { Login } from "./pages/Login";
import { NewJob } from "./pages/NewJob";
import { Settings } from "./pages/Settings";
import type { EnginesResponse, Info, ServerStatus } from "./types";
import { parseRoute } from "./util";

function useHashRoute(): string[] {
  const [route, setRoute] = useState(() => parseRoute(window.location.hash));
  useEffect(() => {
    const on = () => setRoute(parseRoute(window.location.hash));
    window.addEventListener("hashchange", on);
    return () => window.removeEventListener("hashchange", on);
  }, []);
  return route;
}

export function App() {
  const { t, lang, setLang } = useI18n();
  const route = useHashRoute();
  const [info, setInfo] = useState<Info | null>(null);
  const [offline, setOffline] = useState(false);
  const [authed, setAuthed] = useState(false);
  const [engines, setEngines] = useState<EnginesResponse | null>(null);
  const [servers, setServers] = useState<ServerStatus[]>([]);

  setApiLang(lang);

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  useEffect(() => {
    setUnauthorizedHandler(() => setAuthed(false));
    api
      .info()
      .then((i) => {
        setInfo(i);
        setAuthed(!i.auth || getToken() !== "");
        // First visit without a saved choice: take the server's pick from Accept-Language.
        let saved = false;
        try {
          saved = localStorage.getItem("terp.lang") !== null;
        } catch {
          /* ignore */
        }
        if (!saved && isLang(i.default_lang) && i.default_lang !== lang) setLang(i.default_lang);
      })
      .catch(() => setOffline(true));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const loadEngines = useCallback(() => {
    api.engines(lang).then(setEngines).catch(() => {});
    api.servers().then((r) => setServers(r.servers)).catch(() => {});
  }, [lang]);
  useEffect(() => {
    if (authed) loadEngines();
  }, [authed, loadEngines]);

  if (offline) return <div className="alert error center">{t("error.offline")}</div>;
  if (!info) return <div className="muted center">{t("common.loading")}</div>;
  if (!authed) return <Login onDone={() => setAuthed(true)} />;

  const [page, arg] = route;
  let body;
  if (page === "new" && arg) body = <NewJob engines={engines} id={arg} maxUploadMb={info.max_upload_mb} servers={servers} />;
  else if (page === "jobs" && arg) body = <JobDetail id={arg} engines={engines} />;
  else if (page === "jobs") body = <Jobs engines={engines} />;
  else if (page === "settings") body = <Settings version={info.version} />;
  else body = <Dashboard engines={engines} />;

  const nav = (href: string, label: string, active: boolean) => (
    <a href={href} className={active ? "active" : ""} aria-current={active ? "page" : undefined}>
      {label}
    </a>
  );

  return (
    <>
      <header className="top">
        <a className="brand" href="#/">
          <Logo /> terp
        </a>
        <nav>
          {nav("#/", t("nav.dashboard"), !page || page === "new")}
          {nav("#/jobs", t("nav.jobs"), page === "jobs")}
          {nav("#/settings", t("nav.settings"), page === "settings")}
        </nav>
        <div className="spacer" />
        <select className="lang-select" value={lang} onChange={(e) => isLang(e.target.value) && setLang(e.target.value)} aria-label={t("nav.language")}>
          {LANGS.map((l) => (
            <option key={l.code} value={l.code}>
              {l.code.toUpperCase()} · {l.name}
            </option>
          ))}
        </select>
        {info.auth && (
          <button
            className="link"
            onClick={() => {
              setToken("");
              setAuthed(false);
            }}
          >
            {t("nav.signout")}
          </button>
        )}
      </header>
      <main>{body}</main>
      <footer className="muted small">
        terp {info.version} · {t("app.tagline")}
      </footer>
    </>
  );
}
