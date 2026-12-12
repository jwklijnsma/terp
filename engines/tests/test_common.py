import json

from terp_engines import ENGINES, REQUIRED, doctor
from terp_engines.common import Result, finding, severity, tool_lang


def test_severity_mapping():
    assert severity("HIGH") == "high"
    assert severity("Critical") == "critical"
    assert severity("warning") == "medium"
    assert severity("error") == "high"
    assert severity("UNKNOWN") == "info"
    assert severity(None) == "info"
    assert severity("bogus") == "info"


def test_tool_lang():
    assert tool_lang("nl") == "nl"
    assert tool_lang("fy") == "nl"  # Frisian readers get Dutch reports
    assert tool_lang("de") == "en"
    assert tool_lang("fr") == "en"


def test_finding_coerces_bad_values():
    f = finding(None, "WARNING", 123, file=None, line="x")
    assert f["rule"] == "" and f["severity"] == "medium" and f["message"] == "123" and f["line"] == 0
    assert finding("R", "low", "m", line=-5)["line"] == 0


def test_result_json_counts():
    r = Result(summary="s", findings=[finding("a", "HIGH", "m"), finding("b", "high", "m"), finding("c", "note", "m")])
    data = json.loads(r.to_json())
    assert data["counts"] == {"critical": 0, "high": 2, "medium": 0, "low": 1, "info": 0}
    assert data["ok"] is True and "error" not in data and "answer" not in data


def test_every_engine_has_requirements():
    assert set(ENGINES) == set(REQUIRED)
    status = doctor()
    assert set(status) == set(ENGINES)
    assert status["bio"] == "ok"  # pure Python, always available
