# terp

**Review, fix, document, secure and discover your infrastructure, with a local
model, in one app.**

A *terp* is the raised mound Frisians built so that everything stayed safe and dry
in one place. This terp does that for your tools: nine local-AI projects under one
web UI, one API and one container, and no code or scan data leaves your network.

![The terp overview](assets/dashboard.png)

<div class="grid cards" markdown>

-   :material-rocket-launch: **[Install](getting-started/install.md)**

    One container: `docker run` with a token and your Ollama servers.

-   :material-puzzle: **[The engines](usage/engines.md)**

    Ansible, Helm and BIO2 review, fix plans, PR fixes, docs, Q&A,
    vulnerabilities, pentests and network discovery.

-   :material-translate: **[Five languages](usage/languages.md)**

    English, Nederlands, Frysk, Deutsch and Français, in the UI and the API.

-   :material-api: **[HTTP API](usage/api.md)**

    Everything the UI does, from scripts and pipelines.

</div>

## What is in it

| Area | Engine | Comes from |
|---|---|---|
| **Review** | Ansible review | [ansreview](https://github.com/jwklijnsma/ansreview) |
| | Helm review | [helmreview](https://github.com/jwklijnsma/helmreview) |
| | BIO2 compliance check | [Test-bio-pipeline-check](https://github.com/jwklijnsma/Test-bio-pipeline-check) |
| **Fix** | Fix plan | [fixplan](https://github.com/jwklijnsma/fixplan) |
| | Green light for a PR | [greenlight](https://github.com/jwklijnsma/greenlight) |
| **Docs & knowledge** | Documentation | [docpipe](https://github.com/jwklijnsma/docpipe) |
| | Ask the knowledge base | [lorekeeper](https://github.com/jwklijnsma/lorekeeper) |
| **Security** | Vulnerability board | [vulnboard](https://github.com/jwklijnsma/vulnboard) |
| | Pentest | [PenLocal-lite](https://github.com/jwklijnsma/Penlocal-lite) |
| **Discover** | Network discovery | [labscout](https://github.com/jwklijnsma/labscout) |

Every engine reports in the same shape — findings with a severity, a file and a
line, plus downloadable reports — so the UI shows a Helm review, a BIO check and a
CVE list the same way.

## How it fits together

```mermaid
flowchart LR
  U[Browser / API client] -->|HTTPS + token| G[terp Go core]
  G --> Q[(job queue + store)]
  Q --> P[prepare input<br/>upload · git clone · path]
  P --> E[python -m terp_engines &lt;engine&gt;]
  E --> T[ansreview · helmreview · fixplan<br/>greenlight · docpipe · lorekeeper<br/>vulnboard · PenLocal-lite · labscout · BIO]
  T --> O[(your Ollama servers)]
  E -->|one JSON result| G
```

The Go core does the web UI, the API, authentication, the queue, input handling
and the choice of Ollama server. Each original tool keeps doing what it already does
well; a small adapter turns its report into terp's format. See
[How it works](reference/architecture.md).
