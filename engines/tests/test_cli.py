import json
import subprocess
import sys

from conftest import run_engine


def test_doctor_prints_json():
    out = subprocess.run([sys.executable, "-m", "terp_engines", "--doctor"], capture_output=True, text=True, check=True)
    status = json.loads(out.stdout)
    assert "ansible" in status and "labscout" in status


def test_unknown_engine(job):
    res, _, code = run_engine("nope", job("nope"))
    assert code == 2 and res["ok"] is False and "unknown engine" in res["error"]


def test_engine_error_is_reported(job):
    spec = job("bio")
    spec["input"] = {"kind": "path", "path": "/does/not/exist"}
    res, _, code = run_engine("bio", spec)
    assert code == 1 and res["ok"] is False and "not found" in res["error"]


def test_missing_tool_is_a_clean_error():
    import pytest

    from terp_engines.common import EngineError, require

    with pytest.raises(EngineError, match="no-such-tool-xyz is not installed"):
        require("no-such-tool-xyz")


def test_venv_tools_found_without_activation(job):
    # terp starts the venv's python directly; the tools next to it must be found
    res, log, code = run_engine("bio", job("bio", "mixed"), env={"PATH": "/nonexistent"})
    assert code == 0, log
