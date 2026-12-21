import { useCallback, useEffect, useState } from "react";
import { api, getToken, setApiLang, setToken, setUnauthorizedHandler } from "./api";
import { usePoll } from "./components";
import { isLang, useI18n } from "./i18n";
import { EnginePage } from "./pages/Engine";
import { Login } from "./pages/Login";
import { Overview } from "./pages/Overview";
import { Settings } from "./pages/Settings";
import { JobsDrawer, Sidebar, Topbar } from "./shell";
import type { EnginesResponse, Info, Job, ServerStatus } from "./types";
import { isActive, parseRoute } from "./util";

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
  const [jobs, setJobs] = useState<Job[]>([]);
  const [drawer, setDrawer] = useState(false);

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
        setAuthed(!i.auth || !!i.user || getToken() !== "");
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

  const loadJobs = useCallback(() => {
    api.jobs({ limit: 300 }).then((r) => setJobs(r.jobs)).catch(() => {});
  }, []);
  const loadServers = useCallback(() => {
    api.servers().then((r) => setServers(r.servers)).catch(() => {});
  }, []);

  useEffect(() => {
    if (!authed) return;
    api.engines(lang).then(setEngines).catch(() => {});
  }, [authed, lang]);
  useEffect(() => {
    if (!authed) return;
    loadJobs();
    loadServers();
  }, [authed, loadJobs, loadServers]);
  const busy = jobs.some(isActive);
  usePoll(loadJobs, busy ? 2500 : 10000, authed);
  usePoll(loadServers, 30000, authed);

  if (offline) return <div className="alert error center">{t("error.offline")}</div>;
  if (!info) return <div className="muted center">{t("common.loading")}</div>;
  if (!authed) return <Login onDone={() => setAuthed(true)} sso={!!info?.sso} />;

  // routes: #/  #/e/<engine>[/<job>]  #/settings   (old #/jobs/<id> links still work)
  let [page, arg, arg2] = route;
  if (page === "jobs" && arg) {
    const j = jobs.find((x) => x.id === arg);
    if (j) [page, arg, arg2] = ["e", j.engine, j.id];
  }
  const engine = page === "e" ? engines?.engines.find((e) => e.id === arg) : undefined;

  let body;
  if (page === "settings") body = <Settings version={info.version} />;
  else if (page === "e" && engines && engine)
    body = (
      <EnginePage
        engines={engines}
        engine={engine}
        jobId={arg2}
        runs={jobs.filter((j) => j.engine === engine.id)}
        servers={servers}
        maxUploadMb={info.max_upload_mb}
        onStarted={loadJobs}
      />
    );
  else if (page === "e" && engines) body = <p className="alert error">{t("job.not_found")}</p>;
  else body = <Overview engines={engines} jobs={jobs} servers={servers} />;

  return (
    <div className="shell">
      <Topbar
        info={info}
        servers={servers}
        jobs={jobs}
        onJobs={() => setDrawer(true)}
        onSignOut={
          info.auth && !info.user
            ? () => {
                setToken("");
                setAuthed(false);
              }
            : undefined
        }
      />
      <div className="body">
        <Sidebar engines={engines} jobs={jobs} current={page === "e" ? (arg ?? "") : page === "settings" ? "settings" : ""} />
        <main>{body}</main>
      </div>
      <JobsDrawer open={drawer} onClose={() => setDrawer(false)} jobs={jobs} engines={engines} onChanged={loadJobs} />
    </div>
  );
}
