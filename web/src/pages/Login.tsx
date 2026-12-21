import { useState, type FormEvent } from "react";
import { api, ApiError, setToken } from "../api";
import { Logo } from "../components";
import { useI18n } from "../i18n";

export function Login({ onDone, sso = false }: { onDone: () => void; sso?: boolean }) {
  const { t } = useI18n();
  const [value, setValue] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setToken(value.trim());
    try {
      await api.stats(); // any authenticated call
      onDone();
    } catch (err) {
      setToken("");
      setError(
        err instanceof ApiError && err.status === 403
          ? t("login.ip")
          : err instanceof ApiError && err.status === 401
            ? t("login.wrong")
            : t("error.offline"),
      );
    } finally {
      setBusy(false);
    }
  }

  if (sso) {
    // SSO is on: the token form is hidden. The proxy signs people in; scripts use the Bearer header.
    return (
      <div className="login">
        <div className="panel">
          <div className="brand big">
            <Logo size={40} /> terp
          </div>
          <p className="muted">{t("app.tagline")}</p>
          <h2>{t("login.title")}</h2>
          <p className="small muted">{t("login.sso")}</p>
          <button className="primary" onClick={() => window.location.reload()}>
            {t("login.sso_retry")}
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="login">
      <form className="panel" onSubmit={submit}>
        <div className="brand big">
          <Logo size={40} /> terp
        </div>
        <p className="muted">{t("app.tagline")}</p>
        <h2>{t("login.title")}</h2>
        <p className="small muted">{t("login.help")}</p>
        <label>
          {t("login.token")}
          <input type="password" autoComplete="current-password" value={value} onChange={(e) => setValue(e.target.value)} required autoFocus />
        </label>
        {error && <div className="alert error">{error}</div>}
        <button className="primary" disabled={busy || !value.trim()}>
          {t("login.submit")}
        </button>
      </form>
    </div>
  );
}
