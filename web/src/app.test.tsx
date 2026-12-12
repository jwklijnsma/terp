import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { Counts, FindingsTable, StatusBadge } from "./components";
import { I18nProvider, LANGS, MESSAGES, pickLang, translate, type Lang } from "./i18n";
import type { Finding, Job } from "./types";
import { duration, filterFindings, inputLabel, parseNetworks, parseRoute, sortFindings, where } from "./util";

const codes = LANGS.map((l) => l.code);
const enKeys = Object.keys(MESSAGES.en).sort();

describe("translations", () => {
  it("has the five European languages", () => {
    expect(codes).toEqual(["en", "nl", "fy", "de", "fr"]);
  });

  it.each(codes)("%s has every key and no extra ones", (code) => {
    expect(Object.keys(MESSAGES[code]).sort()).toEqual(enKeys);
  });

  it.each(codes)("%s keeps every {placeholder}", (code) => {
    for (const key of enKeys) {
      const want = (MESSAGES.en[key as keyof typeof MESSAGES.en].match(/\{\w+\}/g) ?? []).sort();
      const got = (MESSAGES[code][key as keyof typeof MESSAGES.en].match(/\{\w+\}/g) ?? []).sort();
      expect(got, `${code} ${key}`).toEqual(want);
    }
  });

  it.each(codes.filter((c) => c !== "en"))("%s is actually translated", (code) => {
    // A few labels may equal English (Token, Git, Info); most must not.
    const same = enKeys.filter((k) => MESSAGES[code][k as keyof typeof MESSAGES.en] === MESSAGES.en[k as keyof typeof MESSAGES.en]);
    expect(same.length / enKeys.length).toBeLessThan(0.2);
  });

  it("fills placeholders", () => {
    expect(translate("de", "new.title", { engine: "Helm-Review" })).toBe("Neuer Auftrag: Helm-Review");
    expect(translate("fy", "dash.server_up", { n: 3 })).toBe("online · 3 modellen");
    expect(translate("fr", "new.file_hint", { max: 200 })).toContain("200 Mo");
  });

  it("picks a language from browser tags", () => {
    expect(pickLang(["fy-NL", "nl-NL"])).toBe("fy");
    expect(pickLang(["fry"])).toBe("fy");
    expect(pickLang(["es-ES", "de-AT"])).toBe("de");
    expect(pickLang(["fr-BE"])).toBe("fr");
    expect(pickLang(["ja", "zh"])).toBe("en");
    expect(pickLang([], "nl")).toBe("nl");
  });
});

const T = (lang: Lang) => (k: Parameters<typeof translate>[1], v?: Record<string, string | number>) => translate(lang, k, v);

describe("util", () => {
  it("formats durations", () => {
    const t = T("en");
    expect(duration(t, "2026-01-01T00:00:00Z", "2026-01-01T00:00:42Z")).toBe("42s");
    expect(duration(t, "2026-01-01T00:00:00Z", "2026-01-01T00:02:05Z")).toBe("2m 5s");
    expect(duration(t, "2026-01-01T00:00:00Z", "2026-01-01T01:30:00Z")).toBe("1h 30m");
    expect(duration(T("nl"), "2026-01-01T00:00:00Z", "2026-01-01T01:30:00Z")).toBe("1u 30m");
    expect(duration(t)).toBe("–");
  });

  it("describes inputs", () => {
    expect(inputLabel({ kind: "git", url: "https://git.example.com/a/b.git", ref: "main" })).toBe("git.example.com/a/b.git@main");
    expect(inputLabel({ kind: "pr", forge: "gitlab", repo: "grp/app", number: 7 })).toBe("gitlab:grp/app#7");
    expect(inputLabel({ kind: "question", text: "How do I\nreset it?" })).toBe("How do I");
    expect(inputLabel({ kind: "networks", networks: ["192.168.1.0/24", "192.168.2.0/24"] })).toBe("192.168.1.0/24, 192.168.2.0/24");
  });

  it("parses networks and routes", () => {
    expect(parseNetworks(" 192.168.1.0/24\n\n192.168.2.0/24, 10.0.0.0/24 ")).toEqual(["192.168.1.0/24", "192.168.2.0/24", "10.0.0.0/24"]);
    expect(parseRoute("#/jobs/abc")).toEqual(["jobs", "abc"]);
    expect(parseRoute("")).toEqual([]);
    expect(parseRoute("#/new/%E2%9C%93")).toEqual(["new", "✓"]);
    expect(parseRoute("#/bad/%E0%A4%A")).toEqual(["bad", "%E0%A4%A"]);
  });

  const fs: Finding[] = [
    { rule: "B", severity: "low", message: "minor", file: "b.yml", line: 2 },
    { rule: "A", severity: "critical", message: "secret in vars", file: "a.yml", line: 9, suggestion: "use vault" },
    { rule: "C", severity: "high", message: "privileged", file: "a.yml" },
  ];

  it("sorts and filters findings", () => {
    expect(sortFindings(fs).map((f) => f.rule)).toEqual(["A", "C", "B"]);
    expect(filterFindings(fs, "VAULT", "").map((f) => f.rule)).toEqual(["A"]);
    expect(filterFindings(fs, "", "high").map((f) => f.rule)).toEqual(["C"]);
    expect(where(fs[1])).toBe("a.yml:9");
    expect(where(fs[2])).toBe("a.yml");
  });
});

const render = (lang: Lang, node: React.ReactNode) => renderToStaticMarkup(<I18nProvider lang={lang}>{node}</I18nProvider>);

describe("components", () => {
  it.each(codes)("status badges render in %s", (code) => {
    for (const s of ["queued", "running", "done", "failed", "cancelled"] as Job["status"][]) {
      const html = render(code, <StatusBadge status={s} />);
      expect(html).toContain(MESSAGES[code][`status.${s}`]);
    }
  });

  it("renders findings in Frisian, sorted, without turning text into HTML", () => {
    const html = render("fy", <FindingsTable findings={[...[{ rule: "X1", severity: "low", message: "<img src=x onerror=alert(1)>" } as Finding], { rule: "X2", severity: "critical", message: "geheim" }]} />);
    expect(html).toContain("Kritysk");
    expect(html).toContain("Earnst");
    expect(html.indexOf("X2")).toBeLessThan(html.indexOf("X1"));
    expect(html).not.toContain("<img");
    expect(html).toContain("&lt;img");
  });

  it("shows an empty state", () => {
    expect(render("de", <FindingsTable findings={[]} />)).toContain("Keine Befunde.");
  });

  it("shows only non-zero counts", () => {
    const html = render("en", <Counts counts={{ critical: 0, high: 2, medium: 0, low: 1, info: 0 }} />);
    expect(html).toContain("sev-high");
    expect(html).toContain("sev-low");
    expect(html).not.toContain("sev-critical");
  });
});
