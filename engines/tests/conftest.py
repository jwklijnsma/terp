from __future__ import annotations

import json
import os
import shutil
import stat
import subprocess
import sys
from pathlib import Path

import pytest

FIXTURES = Path(__file__).parent / "fixtures"


def run_engine(engine: str, spec: dict, env: dict | None = None) -> tuple[dict, str, int]:
    """Run `python -m terp_engines <engine>` like the Go core does. Returns
    (result, log, exit code)."""
    full_env = dict(os.environ)
    if env:
        full_env.update(env)
    proc = subprocess.run(
        [sys.executable, "-m", "terp_engines", engine],
        input=json.dumps(spec),
        capture_output=True,
        text=True,
        env=full_env,
        timeout=300,
    )
    last = [ln for ln in proc.stdout.splitlines() if ln.startswith("{")]
    assert last, f"no JSON result.\nstdout:\n{proc.stdout}\nstderr:\n{proc.stderr}"
    return json.loads(last[-1]), proc.stderr, proc.returncode


@pytest.fixture
def job(tmp_path):
    """Build a job spec around a copy of a fixture (engines may write caches)."""

    def make(engine: str, fixture: str | None = None, **kw) -> dict:
        work = tmp_path / "work"
        work.mkdir(exist_ok=True)
        inp = kw.pop("input", {"kind": "none"})
        if fixture:
            src = work / "src"
            shutil.copytree(FIXTURES / fixture, src)
            inp = {"kind": "path", "path": str(src)}
        return {
            "engine": engine,
            "input": inp,
            "options": kw.pop("options", {}),
            "lang": kw.pop("lang", "en"),
            "work_dir": str(work),
            "out_dir": str(tmp_path / "out"),
            "state_dir": str(tmp_path / "state"),
            "ollama": {"name": "test", "url": "http://127.0.0.1:9"},  # nothing listens here
        }

    return make


@pytest.fixture
def fake_bin(tmp_path):
    """Put a fake tool on PATH. The script logs its argv to <name>.args."""
    bindir = tmp_path / "bin"
    bindir.mkdir()

    def make(name: str, script: str) -> Path:
        p = bindir / name
        p.write_text(f'#!/bin/sh\necho "$@" > {bindir}/{name}.args\n{script}\n')
        p.chmod(p.stat().st_mode | stat.S_IEXEC)
        return bindir

    return make


def needs(*tools: str):
    missing = [t for t in tools if shutil.which(t) is None]
    return pytest.mark.skipif(bool(missing), reason=f"not installed: {', '.join(missing)}")
