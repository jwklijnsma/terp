import { useState, type FormEvent } from "react";
import { api, ApiError, setToken } from "../api";
import { Logo } from "../components";
import { useI18n } from "../i18n";

export function Login({ onDone }: { onDone: () => void }) {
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
      setError(err instanceof ApiError && err.status === 401 ? t("login.wrong") : t("error.offline"));
    } finally {
      setBusy(false);
    }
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
