"""Security engines: vulnboard (Trivy per base image) and PenLocal-lite (pentest)."""

from __future__ import annotations

from .common import EngineError, Result, Spec, artifacts, finding, read_json, require, run


def vulnboard(spec: Spec) -> Result:
    require("vulnboard")
    out = spec.out_dir / "vulnboard"
    db = spec.state("vulnboard") / "history.sqlite"  # trends and MTTR need history
    cmd = ["vulnboard", "scan", "--out", str(out), "--db", str(db), "--host", spec.ollama_url, "--fail-on", "none"]
    if spec.model:
        cmd += ["--model", spec.model]
    if spec.opt("demo", False):
        cmd.append("--demo")
    else:
        require("trivy", "or tick demo data")
    ns = str(spec.opt("namespaces", "")).strip()
    if ns:
        cmd += ["--namespaces", ns]
    run(cmd, cwd=spec.out_dir)

    report = read_json(out / "report.json")
    totals = report.get("totals") or {}
    findings = []
    for cve in (report.get("top_cves") or [])[:200]:
        cid = cve.get("cve") or cve.get("id") or ""
        apps = cve.get("apps") or []
        pkgs = ", ".join(map(str, (cve.get("pkgs") or [])[:5]))
        msg = f"{pkgs or cid} in {len(apps)} app(s)"
        if apps:
            msg += ": " + ", ".join(map(str, apps[:5])) + (" ..." if len(apps) > 5 else "")
        fixed = cve.get("fixed_version") or cve.get("fixed") or ""
        findings.append(
            finding(
                cid,
                cve.get("severity"),
                msg,
                title=cve.get("title") or cid,
                source="trivy",
                category=f"{cve.get('layer') or 'image'} layer",
                suggestion=f"upgrade to {fixed}" if fixed else "",
            )
        )
    open_ = totals.get("open") or {}
    summary = (
        f"{totals.get('apps', 0)} apps on {totals.get('base_images', 0)} base images: "
        f"{open_.get('CRITICAL', 0)} critical, {open_.get('HIGH', 0)} high open; "
        f"{totals.get('unique_cves', 0)} unique CVEs"
    )
    bases = [
        {k: b.get(k) for k in ("name", "os", "app_count", "unique_cves", "fixable_cves", "impact")}
        for b in (report.get("base_images") or [])[:50]
    ]
    return Result(summary=summary, findings=findings, metrics={"totals": totals, "base_images": bases}, artifacts=artifacts(spec.out_dir))


def pentest(spec: Spec) -> Result:
    """PenLocal-lite. demo runs offline with a mock brain. plan and run need a scope
    file; run only happens when TERP_ENABLE_PENTEST is on (the Go core checks this)
    and never auto-approves risky commands."""
    require("penlocal")
    mode = str(spec.opt("mode", "demo"))
    toolpack = str(spec.opt("toolpack", "web"))
    work = spec.out_dir / "penlocal"
    env = {"OLLAMA_HOST": spec.ollama_url}
    if mode == "demo":
        cmd = ["penlocal", "demo", "--workdir", str(work), "--toolpack", toolpack, "--html"]
    elif mode in ("plan", "run"):
        scope = spec.input.get("path")
        if not scope:
            raise EngineError("plan and run need a scope file")
        cmd = ["penlocal", mode, "--scope", str(scope), "--workdir", str(work), "--toolpack", toolpack]
        if mode == "run":
            cmd += ["--html", "--yes"]  # --yes confirms the scope; risky steps stay denied
    else:
        raise EngineError(f"unknown mode {mode}")
    proc = run(cmd, cwd=spec.out_dir, env=env, capture=(mode == "plan"))

    if mode == "plan":
        (spec.out_dir / "threat-model.md").write_text(proc.stdout or "", encoding="utf-8")
        return Result(summary="threat model written; nothing was executed", artifacts=artifacts(spec.out_dir))

    report = read_json(work / "reports" / "report.json")
    findings = [
        finding(
            f.get("cwe") or "pentest",
            f.get("severity"),
            f.get("description"),
            title=f.get("title"),
            source="penlocal",
            category=f.get("component"),
            suggestion=f.get("recommendation"),
        )
        for f in report.get("findings", [])
    ]
    chains = report.get("chains") or []
    summary = report.get("summary") or {}
    return Result(
        summary=f"{mode}: {len(findings)} finding(s), {len(chains)} attack chain(s), score {summary.get('weighted_score', 0)}",
        findings=findings,
        metrics={"chains": chains, "threat_model": (report.get("threat_model") or {}).get("summary", ""), "mode": mode},
        artifacts=artifacts(spec.out_dir),
    )
