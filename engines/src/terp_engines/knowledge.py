"""Docs & knowledge engines: docpipe (write docs) and lorekeeper (ask questions)."""

from __future__ import annotations

import json
import re

from .common import EngineError, Result, Spec, artifacts, require, run


def _slug(name: str) -> str:
    s = re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")
    return s or "docs"


def docpipe(spec: Spec) -> Result:
    require("docpipe")
    path = spec.path
    name = _slug(path.name if path.is_dir() else path.stem)
    cmd = ["docpipe", "--no-color", "--ollama", spec.ollama_url]
    if spec.model:
        cmd += ["--model", spec.model]
    cmd += [
        "run",
        "--dir",
        str(path),
        "--name",
        name,
        "--output",
        f"{name}.md",
        "--primary-lang",
        spec.lang,  # docpipe writes any language with the model
        "--no-translate",
        "--skip-preflight",
    ]
    if spec.opt("fast", True):
        cmd.append("--fast")
    if spec.opt("dry_run", False):
        cmd.append("--dry-run")
    run(cmd, cwd=spec.out_dir)

    files = artifacts(spec.out_dir)
    pages = [f for f in files if f.endswith(".md")]
    if spec.opt("dry_run", False):
        summary = "dry run: sources scanned and selected, no pages written"
    else:
        if not pages:
            raise EngineError("docpipe finished but wrote no pages; see the log")
        summary = f"{len(pages)} page(s) written"
    return Result(summary=summary, metrics={"pages": pages}, artifacts=files)


def lorekeeper(spec: Spec) -> Result:
    """Ask the knowledge base. The index and its sources come from lorekeeper's own
    config (LOREKEEPER_CONFIG); index it with `lorekeeper index` or its timer."""
    require("lorekeeper")
    question = (spec.input.get("text") or "").strip()
    if not question:
        raise EngineError("ask a question")
    cmd = ["lorekeeper", "ask", "--json", "--host", spec.ollama_url]
    if spec.model:
        cmd += ["--model", spec.model]
    top_k = str(spec.opt("top_k", "")).strip()
    if top_k.isdigit() and 0 < int(top_k) <= 50:
        cmd += ["-k", top_k]
    # lorekeeper answers in the language of the question; say which one we want.
    lang_hint = {
        "nl": "Antwoord in het Nederlands.",
        "fy": "Antwurdzje yn it Frysk.",
        "de": "Antworte auf Deutsch.",
        "fr": "Réponds en français.",
    }.get(spec.lang, "")
    cmd.append(f"{question}\n\n{lang_hint}".strip())
    proc = run(cmd, cwd=spec.out_dir, capture=True)

    try:
        data = json.loads((proc.stdout or "").strip().splitlines()[-1])
    except (IndexError, json.JSONDecodeError) as e:
        raise EngineError("lorekeeper gave no JSON answer; see the log") from e
    answer = str(data.get("answer") or "").strip()
    sources = data.get("sources") or data.get("passages") or []
    (spec.out_dir / "answer.md").write_text(f"# {question}\n\n{answer}\n", encoding="utf-8")
    return Result(
        summary=f"answered from {len(sources)} passage(s)",
        answer=answer,
        sources=sources,
        artifacts=artifacts(spec.out_dir),
    )
