"""Shared helpers for the adapters: the job spec, running a tool, building a result."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

SEVERITIES = ("critical", "high", "medium", "low", "info")

_SEV_ALIASES = {
    "error": "high",
    "warning": "medium",
    "warn": "medium",
    "note": "low",
    "negligible": "info",
    "unknown": "info",
    "none": "info",
}


def severity(value: Any) -> str:
    """Map any tool's severity word to one of SEVERITIES."""
    s = str(value or "").strip().lower()
    s = _SEV_ALIASES.get(s, s)
    return s if s in SEVERITIES else "info"


def tool_lang(lang: str) -> str:
    """The report language for tools that speak en and nl.

    Frisian readers get Dutch (closer than English); German and French get English.
    """
    return "nl" if lang in ("nl", "fy") else "en"


class EngineError(Exception):
    """A problem the user should see (missing tool, bad input...)."""


@dataclass
class Spec:
    engine: str
    input: dict[str, Any]
    options: dict[str, Any]
    lang: str
    work_dir: Path
    out_dir: Path
    ollama: dict[str, Any]
    state_dir: Path | None = None

    @classmethod
    def from_json(cls, data: dict[str, Any]) -> Spec:
        out = Path(data["out_dir"])
        state = data.get("state_dir") or os.environ.get("TERP_STATE_DIR")
        return cls(
            engine=data["engine"],
            input=data.get("input") or {},
            options=data.get("options") or {},
            lang=data.get("lang") or "en",
            work_dir=Path(data.get("work_dir") or out.parent / "work"),
            out_dir=out,
            ollama=data.get("ollama") or {},
            state_dir=Path(state) if state else None,
        )

    def opt(self, name: str, default: Any = None) -> Any:
        v = self.options.get(name, default)
        return default if v is None else v

    @property
    def path(self) -> Path:
        p = self.input.get("path")
        if not p:
            raise EngineError("this engine needs a folder or file as input")
        path = Path(p)
        if not path.exists():
            raise EngineError(f"input not found: {path}")
        return path

    @property
    def ollama_url(self) -> str:
        return self.ollama.get("url") or os.environ.get("OLLAMA_HOST", "http://127.0.0.1:11434")

    @property
    def model(self) -> str:
        return self.ollama.get("model") or ""

    def state(self, name: str) -> Path:
        """A folder that survives between jobs (history databases, indexes)."""
        base = self.state_dir or (self.out_dir / ".state")
        p = base / name
        p.mkdir(parents=True, exist_ok=True)
        return p


@dataclass
class Result:
    ok: bool = True
    summary: str = ""
    findings: list[dict[str, Any]] = field(default_factory=list)
    plan: Any = None
    answer: str = ""
    sources: Any = None
    metrics: Any = None
    artifacts: list[str] = field(default_factory=list)
    error: str = ""

    def to_json(self) -> str:
        counts = {s: 0 for s in SEVERITIES}
        for f in self.findings:
            f["severity"] = severity(f.get("severity"))
            counts[f["severity"]] += 1
        data: dict[str, Any] = {
            "ok": self.ok,
            "summary": self.summary,
            "counts": counts,
            "findings": self.findings,
            "artifacts": self.artifacts,
        }
        for key in ("plan", "sources", "metrics"):
            if getattr(self, key) is not None:
                data[key] = getattr(self, key)
        if self.answer:
            data["answer"] = self.answer
        if self.error:
            data["error"] = self.error
        return json.dumps(data, ensure_ascii=False, separators=(",", ":"))


def finding(
    rule: Any,
    sev: Any,
    message: Any,
    *,
    file: Any = "",
    line: Any = 0,
    title: Any = "",
    source: Any = "",
    category: Any = "",
    suggestion: Any = "",
) -> dict[str, Any]:
    """One finding in terp's shape. Every field is coerced, so odd tool output can't
    break the result."""
    try:
        ln = int(line or 0)
    except (TypeError, ValueError):
        ln = 0
    return {
        "rule": str(rule or ""),
        "severity": severity(sev),
        "title": str(title or ""),
        "message": str(message or ""),
        "file": str(file or ""),
        "line": max(ln, 0),
        "source": str(source or ""),
        "category": str(category or ""),
        "suggestion": str(suggestion or ""),
    }


def require(binary: str, hint: str = "") -> str:
    path = shutil.which(binary)
    if not path:
        raise EngineError(f"{binary} is not installed" + (f" ({hint})" if hint else ""))
    return path


def run(
    cmd: list[str], *, cwd: Path | None = None, ok_codes: tuple[int, ...] = (0,), env: dict[str, str] | None = None, capture: bool = False
) -> subprocess.CompletedProcess:
    """Run a tool. Its output goes to stderr (the job log); with capture=True stdout is
    also returned. An exit code outside ok_codes raises EngineError."""
    printable = " ".join(cmd)
    print(f"terp: $ {printable}", file=sys.stderr, flush=True)
    full_env = dict(os.environ)
    if env:
        full_env.update(env)
    proc = subprocess.run(
        cmd,
        cwd=str(cwd) if cwd else None,
        env=full_env,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE if capture else sys.stderr,
        stderr=sys.stderr,
        text=True,
        check=False,
    )
    if capture and proc.stdout:
        sys.stderr.write(proc.stdout[-20000:])
        sys.stderr.flush()
    if proc.returncode not in ok_codes:
        raise EngineError(f"{cmd[0]} exited with code {proc.returncode}; see the log")
    return proc


def read_json(path: Path) -> Any:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError as e:
        raise EngineError(f"the tool wrote no report ({path.name})") from e
    except json.JSONDecodeError as e:
        raise EngineError(f"the report {path.name} is not valid JSON: {e}") from e


def artifacts(out_dir: Path, *, limit: int = 200) -> list[str]:
    """Report files the user can download, relative to out_dir."""
    keep = {".md", ".json", ".sarif", ".html", ".txt", ".csv", ".yaml", ".yml"}
    found: list[str] = []
    for p in sorted(out_dir.rglob("*")):
        rel = p.relative_to(out_dir)
        if any(part.startswith(".") for part in rel.parts):
            continue
        if p.is_file() and p.suffix.lower() in keep:
            found.append(rel.as_posix())
            if len(found) >= limit:
                break
    return found


def count_line(findings: list[dict[str, Any]]) -> str:
    counts = {s: 0 for s in SEVERITIES}
    for f in findings:
        counts[severity(f.get("severity"))] += 1
    parts = [f"{n} {s}" for s, n in counts.items() if n]
    if not parts:
        return "no findings"
    return f"{len(findings)} finding(s): " + ", ".join(parts)
