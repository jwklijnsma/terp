"""Discover engine: labscout (scan, identify, plan monitoring and NetBox)."""

from __future__ import annotations

import ipaddress

from .common import EngineError, Result, Spec, artifacts, finding, read_json, require, run


def labscout(spec: Spec) -> Result:
    require("labscout")
    require("nmap", "labscout scans with nmap")
    nets = spec.input.get("networks") or []
    for n in nets:  # the Go core validated them; check again, this is a scanner
        ipaddress.ip_network(n, strict=False)
    if not nets:
        raise EngineError("give at least one network")
    state = spec.out_dir / "labscout"
    cmd = ["labscout", "run", *nets, "--state-dir", str(state)]
    if spec.model:
        cmd += ["--model", spec.model]
    if not spec.opt("use_llm", True):
        cmd.append("--no-ai")
    run(cmd, cwd=spec.out_dir, env={"OLLAMA_HOST": spec.ollama_url})

    plan_file = next(iter(sorted(state.rglob("plan.json"))), None)
    if plan_file is None:
        raise EngineError("labscout wrote no plan.json; see the log")
    data = read_json(plan_file)
    hosts = data.get("hosts") if isinstance(data, dict) else None
    hosts = hosts if isinstance(hosts, list) else []
    plan = data.get("plan") if isinstance(data, dict) else None
    findings = []
    for h in hosts[:1000]:
        if not isinstance(h, dict):
            continue
        ident = h.get("identity") or {}
        ports = ", ".join(str(p.get("port")) for p in (h.get("ports") or [])[:12] if isinstance(p, dict))
        what = ident.get("display_name") or ident.get("app") or "unidentified"
        if ident.get("version"):
            what += f" {ident['version']}"
        name = h.get("hostname") or h.get("name") or ""
        findings.append(
            finding(
                ident.get("app") or "host",
                "info",
                f"{h.get('ip', '?')} {name}: {what}" + (f" (ports {ports})" if ports else ""),
                title=what,
                source=ident.get("source") or "labscout",
                category=ident.get("category") or "inventory",
                suggestion=f"monitor {ident.get('scheme', 'http')}://{h.get('ip')}:{ident['web_port']}{ident.get('health_path', '/')}"
                if ident.get("web_port")
                else "",
            )
        )
    identified = sum(1 for h in hosts if isinstance(h, dict) and (h.get("identity") or {}).get("app"))
    return Result(
        summary=f"{len(hosts)} host(s) in {', '.join(nets)}, {identified} identified; plan ready for review",
        findings=findings,
        metrics={"hosts": len(hosts), "identified": identified, "networks": nets, "plan": plan},
        artifacts=artifacts(spec.out_dir),
    )
