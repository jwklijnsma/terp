# Languages

terp speaks five European languages, in the UI and in API messages:

| Code | Language |
|---|---|
| `en` | English |
| `nl` | Nederlands |
| `fy` | Frysk (West Frisian) |
| `de` | Deutsch |
| `fr` | Français |

![Settings in Frisian](../assets/settings-frisian.png)

## How terp picks the language

1. The language you chose in the menu or under **Settings** (kept in your browser).
2. Otherwise your browser's languages, in order (`Accept-Language`). `fy`, `fy-NL`
   and `fry` all mean Frisian.
3. Otherwise `TERP_LANG` (default English).

API clients choose with `?lang=fy` or the header `X-Terp-Lang: fy`.

## Reports

Each job has a **report language** (the form defaults to the UI language):

| Engine | What follows the report language |
|---|---|
| docpipe | the documentation itself, in any of the five |
| lorekeeper | the answer |
| ansreview, helmreview, fixplan | their reports: Dutch for `nl` and `fy`, English for `de` and `fr` |
| others | the tool's own report language (English); the UI around it is translated |

Frisian falls back to Dutch, not English, wherever a Frisian text is missing.

## Adding or fixing a translation

- UI texts: `web/src/i18n/<code>.ts`. TypeScript refuses a missing or extra key.
- Server texts (errors, engine names): `lang/<code>.json`.
- `go run . lang:check` and the tests check that every language has every key and
  keeps every placeholder (`{n}`, `:max`).

A new language needs a file in both places, an entry in `i18n.Supported`
(`app/i18n/i18n.go`) and in `LANGS` (`web/src/i18n/index.tsx`).
