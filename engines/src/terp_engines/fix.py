"""Fix engines: fixplan (a plan for anything) and greenlight (fix a red PR/MR)."""

from __future__ import annotations

import re

from .common import EngineError, Result, Spec, artifacts, count_line, finding, read_json, require, run, tool_lang


def fixplan(spec: Spec) -> Result:
    require("fixplan")
    out = spec.out_dir / "fixplan"
    cmd = [
        "fixplan",
        "plan",
        str(spec.path),
        "-o",
        str(out),
        "-f",
        "md,json,sarif",
        "--fail-on",
        "never",
        "--lang",
        tool_lang(spec.lang),
        "--host",
        spec.ollama_url,
        "--quiet",
    ]
    goal = str(spec.opt("goal", "")).strip()
    if goal:
        cmd += ["--goal", goal]
    if spec.model:
        cmd += ["--model", spec.model]
    if not spec.opt("use_llm", True):
        cmd.append("--no-llm")
    if not spec.opt("use_lint", True):
        cmd.append("--no-lint")
    run(cmd, cwd=spec.out_dir, ok_codes=(0, 1))

    plan = read_json(out / "plan.json")
    findings = [
        finding(
            f.get("rule"),
            f.get("severity"),
            f.get("message"),
            file=f.get("file"),
            line=f.get("line"),
            source=f.get("source"),
            category=f.get("category"),
            suggestion=f.get("suggestion"),
        )
        for f in plan.get("findings", [])
    ]
    steps = [
        {
            "title": s.get("title", ""),
            "why": s.get("why", ""),
            "priority": s.get("priority", ""),
            "files": s.get("files", []),
            "actions": s.get("actions", []),
            "commands": s.get("commands", []),
            "patch": s.get("patch", ""),
            "verify": s.get("verify", []),
        }
        for s in plan.get("steps", [])
    ]
    return Result(
        summary=plan.get("summary") or count_line(findings),
        findings=findings,
        plan={"title": plan.get("title", ""), "generator": plan.get("generator", ""), "steps": steps, "notes": plan.get("notes", [])},
        artifacts=artifacts(spec.out_dir),
    )


_RUN_LINE = re.compile(r"^(?P<key>\S+): (?P<status>\S+) -- (?P<detail>.*)$")
_FILE_LINE = re.compile(r"^\s+(?P<file>.+?): (?P<n>\d+) issue\(s\), ?(?P<mark>.*)$")


def greenlight(spec: Spec) -> Result:
    """Fix one PR/MR. Tokens come from greenlight's own config or environment
    (GITHUB_TOKEN / GITLAB_TOKEN, GREENLIGHT_CONFIG); terp passes none of its own."""
    require("greenlight")
    forge, repo, number = spec.input.get("forge"), spec.input.get("repo"), spec.input.get("number")
    if not (forge and repo and number):
        raise EngineError("greenlight needs a forge, a repo and a PR/MR number")
    cmd = ["greenlight", "--data", str(spec.state("greenlight"))]
    cmd.append("--push" if spec.opt("push", False) else "--no-push")
    cmd += ["pr", "--forge", str(forge), "--repo", str(repo), "--number", str(int(number))]
    proc = run(cmd, cwd=spec.out_dir, ok_codes=(0, 1), capture=True)

    status, detail, findings = "unknown", "", []
    for line in (proc.stdout or "").splitlines():
        m = _RUN_LINE.match(line)
        if m:
            status, detail = m["status"], m["detail"]
            continue
        m = _FILE_LINE.match(line)
        if m:
            fixed = m["mark"].strip() == "fixed"
            findings.append(
                finding(
                    "greenlight",
                    "info" if fixed else "medium",
                    f"{m['n']} issue(s): {'fixed' if fixed else (m['mark'].strip() or 'not fixed')}",
                    file=m["file"],
                    source="greenlight",
                )
            )
    (spec.out_dir / "greenlight.txt").write_text(proc.stdout or "", encoding="utf-8")
    pushed = " (pushed)" if spec.opt("push", False) else " (diff only, nothing pushed)"
    return Result(
        ok=proc.returncode == 0,
        summary=f"{forge}:{repo}#{number}: {status}{pushed}" + (f" -- {detail}" if detail else ""),
        findings=findings,
        metrics={"status": status, "detail": detail},
        artifacts=artifacts(spec.out_dir),
        error="" if proc.returncode == 0 else f"greenlight: {status} {detail}".strip(),
    )
