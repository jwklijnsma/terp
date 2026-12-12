# Web UI

terp looks and works like the other tools in the family (ansreview, helmreview,
fixplan, labscout, vulnboard): a top bar with status pills, a sidebar to pick what
you work on, and the work in the middle.

![An Ansible review](../assets/job-findings.png)

## Top bar

- **Model servers**: one pill per Ollama server, green when it answers, with the
  number of models. Hover for the model names.
- **Jobs**: opens the *Background jobs* drawer: what is running (with **Stop** and a
  live log) and what finished. Jobs keep running when you close the page.
- **Language**: EN, NL, FY, DE, FR. See [Languages](languages.md).

## Sidebar

Every engine, grouped by area, with how often it ran, when, and a coloured bar with
the severities of its last result. **Filter engines…** narrows the list.

## An engine

1. **Input**: pick upload, git, local path, text… An upload can also be **dropped
   anywhere on the form**.
2. **Options** (folded): the engine's own options, the report language and, for
   engines that use the model, which server.
3. **Start** (top right).

Below the form are the engine's **runs**; the selected run shows a status card with
the summary and its reports, and tabs:

| Tab | What |
|---|---|
| Answer | lorekeeper's answer and its sources |
| Fix plan | fixplan's numbered steps: why, what to do, commands, how to check |
| Findings | severity tiles (click one to filter), search, source filter, **by file** or **by rule** |
| Downloads | every report file the tool wrote |
| Details | engine numbers (vulnboard totals, the BIO gate, labscout hosts…) |
| Log | every command terp ran and the tool's output, live while it runs |

## Overview

Counters for running, done and failed jobs, servers and engines, a card per engine
and the latest jobs.

![The overview](../assets/dashboard.png)
