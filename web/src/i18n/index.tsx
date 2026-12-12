import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";
import de from "./de";
import en, { type Key, type Messages } from "./en";
import fr from "./fr";
import fy from "./fy";
import nl from "./nl";

export type Lang = "en" | "nl" | "fy" | "de" | "fr";

export const LANGS: { code: Lang; name: string }[] = [
  { code: "en", name: "English" },
  { code: "nl", name: "Nederlands" },
  { code: "fy", name: "Frysk" },
  { code: "de", name: "Deutsch" },
  { code: "fr", name: "Français" },
];

export const MESSAGES: Record<Lang, Messages> = { en, nl, fy, de, fr };

// BCP 47 tags for dates and numbers. Frisian formats like Dutch.
const LOCALE: Record<Lang, string> = { en: "en-GB", nl: "nl-NL", fy: "fy-NL", de: "de-DE", fr: "fr-FR" };

export function isLang(v: unknown): v is Lang {
  return typeof v === "string" && v in MESSAGES;
}

/** Pick a supported language from tags like "fy-NL" or "de-CH". */
export function pickLang(tags: readonly string[], fallback: Lang = "en"): Lang {
  for (const tag of tags) {
    let code = tag.toLowerCase().split(/[-_]/)[0];
    if (code === "fry") code = "fy";
    if (isLang(code)) return code;
  }
  return fallback;
}

export function translate(lang: Lang, key: Key, vars?: Record<string, string | number>): string {
  let msg: string = MESSAGES[lang][key] ?? (lang === "fy" ? MESSAGES.nl[key] : undefined) ?? en[key] ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) msg = msg.split(`{${k}}`).join(String(v));
  }
  return msg;
}

const STORAGE_KEY = "terp.lang";

function storedLang(): Lang | null {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    return isLang(v) ? v : null;
  } catch {
    return null; // storage can be blocked; the language then lasts for this visit
  }
}

export function initialLang(): Lang {
  const nav = typeof navigator !== "undefined" ? navigator.languages ?? [navigator.language] : [];
  return storedLang() ?? pickLang(nav);
}

type Ctx = {
  lang: Lang;
  setLang: (l: Lang) => void;
  t: (key: Key, vars?: Record<string, string | number>) => string;
  locale: string;
};

const I18nContext = createContext<Ctx | null>(null);

export function I18nProvider({ children, lang: forced }: { children: ReactNode; lang?: Lang }) {
  const [lang, setLangState] = useState<Lang>(forced ?? initialLang());
  const setLang = useCallback((l: Lang) => {
    setLangState(l);
    try {
      localStorage.setItem(STORAGE_KEY, l);
    } catch {
      /* not persisted; fine */
    }
    document.documentElement.lang = l;
  }, []);
  const value = useMemo<Ctx>(
    () => ({ lang, setLang, t: (k, v) => translate(lang, k, v), locale: LOCALE[lang] }),
    [lang, setLang],
  );
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n(): Ctx {
  const ctx = useContext(I18nContext);
  if (!ctx) throw new Error("useI18n outside I18nProvider");
  return ctx;
}

export type { Key };
