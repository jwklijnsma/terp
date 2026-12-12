import { LANGS, useI18n } from "../i18n";

export function Settings({ version }: { version: string }) {
  const { t, lang, setLang } = useI18n();
  return (
    <div className="page settings">
      <h1>{t("settings.title")}</h1>
      <section className="panel">
        <h3>{t("nav.language")}</h3>
        <div className="langs" role="radiogroup" aria-label={t("nav.language")}>
          {LANGS.map((l) => (
            <label key={l.code} className={`lang ${l.code === lang ? "active" : ""}`}>
              <input type="radio" name="lang" value={l.code} checked={l.code === lang} onChange={() => setLang(l.code)} />
              <span className="lang-code">{l.code.toUpperCase()}</span> {l.name}
            </label>
          ))}
        </div>
        <p className="muted small">{t("settings.language_help")}</p>
      </section>
      <p className="muted small">{t("settings.version", { version })}</p>
    </div>
  );
}
