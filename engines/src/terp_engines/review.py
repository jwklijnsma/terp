"""Review engines: ansreview (Ansible), helmreview (Helm) and the BIO2 check."""

from __future__ import annotations

import os
from pathlib import Path

from .common import EngineError, Result, Spec, artifacts, count_line, finding, read_json, require, run, tool_lang


def _reviewer(spec: Spec, tool: str) -> Result:
    """ansreview and helmreview share one CLI: scan PATH -f json -o DIR ..."""
    require(tool)
    path = spec.path
    out = spec.out_dir / tool
    cmd = [
        tool,
        "scan",
        str(path),
        "-f",
        "md,json,sarif",
        "-o",
        str(out),
        "--lang",
        tool_lang(spec.lang),
        "--host",
        spec.ollama_url,
        "--min-severity",
        str(spec.opt("min_severity", "low")),
        "--fail-on",
        "critical",  # exit code: 0 clean, 1 findings; 2+ is a tool failure
        "-q",
    ]
    if spec.model:
        cmd += ["-m", spec.model]
    if not spec.opt("use_llm", True):
        cmd.append("--no-llm")
    if not spec.opt("use_lint", True):
        cmd.append("--no-lint")
    if not os.access(path, os.W_OK):
        cmd.append("--no-cache")  # a read-only repos mount: no cache file in the repo
    run(cmd, cwd=spec.out_dir, ok_codes=(0, 1))

    report = read_json(out / "report.json")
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
        for f in report.get("findings", [])
    ]
    summary = count_line(findings)
    errors = report.get("errors") or []
    if errors:
        summary += f" ({len(errors)} warning(s) from the tool, see the log)"
    return Result(
        summary=summary,
        findings=findings,
        metrics={"units": len(report.get("units") or []), "model": report.get("model"), "tool_errors": errors[:20]},
        artifacts=artifacts(spec.out_dir),
    )


def ansible(spec: Spec) -> Result:
    return _reviewer(spec, "ansreview")


def helm(spec: Spec) -> Result:
    return _reviewer(spec, "helmreview")


def _has_ansible(root: Path) -> bool:
    if root.is_file():
        return root.suffix in (".yml", ".yaml")
    if any((root / d).is_dir() for d in ("roles", "playbooks", "group_vars", "host_vars")):
        return True
    for p in list(root.glob("*.yml"))[:50] + list(root.glob("*.yaml"))[:50]:
        try:
            head = p.read_text(encoding="utf-8", errors="ignore")[:4000]
        except OSError:
            continue
        if "hosts:" in head and ("tasks:" in head or "roles:" in head or "import_playbook" in head):
            return True
    return False


def bio(spec: Spec) -> Result:
    """BIO2 baseline check (vendored from jwklijnsma/Test-bio-pipeline-check).

    The input type is detected: Helm charts where a Chart.yaml is, Ansible when the
    tree looks like a playbook repo, and raw OpenShift manifests otherwise.
    """
    from .vendor import bio_pipeline_check as bio_check

    root = spec.path
    has_chart = root.is_dir() and any(root.rglob("Chart.yaml"))
    has_ansible = _has_ansible(root)
    ansible_path = str(root) if has_ansible else None
    helm_path = str(root) if has_chart else None
    openshift_path = str(root) if not (has_chart or has_ansible) else None
    kinds = [k for k, v in (("ansible", ansible_path), ("helm", helm_path), ("openshift", openshift_path)) if v]
    print(f"terp: BIO check on {root} as {', '.join(kinds)}", flush=True)

    try:
        raw = bio_check.run_checks(ansible_path, helm_path, openshift_path)
    except Exception as e:  # the vendored checker is defensive, but never crash the job
        raise EngineError(f"BIO check failed: {e}") from e

    findings = []
    for f in raw:
        d = f.to_dict()
        file = d.get("file") or ""
        try:
            file = str(Path(file).resolve().relative_to(root.resolve() if root.is_dir() else root.parent.resolve()))
        except ValueError:
            pass
        findings.append(
            finding(
                d.get("check_id"),
                d.get("severity"),
                d.get("message"),
                file=file,
                line=d.get("line"),
                source="bio",
                category=d.get("control_category"),
            )
        )

    out = spec.out_dir / "bio"
    out.mkdir(parents=True, exist_ok=True)
    (out / "report.json").write_text(bio_check.format_json(raw), encoding="utf-8")
    (out / "report.txt").write_text(bio_check.format_text(raw), encoding="utf-8")

    threshold = str(spec.opt("fail_on", "high"))
    order = ["low", "medium", "high", "critical"]
    gate = [f for f in findings if f["severity"] in order and order.index(f["severity"]) >= order.index(threshold)]
    verdict = "FAIL" if gate else "PASS"
    categories: dict[str, int] = {}
    for f in findings:
        categories[f["category"]] = categories.get(f["category"], 0) + 1
    return Result(
        summary=f"BIO gate {verdict} (from {threshold}): {count_line(findings)}",
        findings=findings,
        metrics={"gate": verdict, "fail_on": threshold, "checked_as": kinds, "control_categories": categories},
        artifacts=artifacts(spec.out_dir),
    )
