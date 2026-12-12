"""The adapters against the real tools, offline (no model): what CI runs."""

from conftest import needs, run_engine


@needs("ansreview")
def test_ansible_review(job):
    res, log, code = run_engine("ansible", job("ansible", "ansible-repo", options={"use_llm": False, "use_lint": False}))
    assert code == 0, log
    assert res["ok"] and res["counts"]["high"] >= 1
    rules = {f["rule"] for f in res["findings"]}
    assert any(r.startswith("AR") for r in rules), rules
    assert any(f["file"].startswith("group_vars") for f in res["findings"])
    assert "ansreview/report.json" in res["artifacts"]
    assert "ansreview/report.md" in res["artifacts"]


@needs("ansreview")
def test_ansible_review_in_dutch_for_frisian(job):
    res, log, code = run_engine("ansible", job("ansible", "ansible-repo", lang="fy", options={"use_llm": False, "use_lint": False}))
    assert code == 0, log
    assert "--lang nl" in log  # the command line is in the log


@needs("helmreview")
def test_helm_review(job):
    res, log, code = run_engine("helm", job("helm", "helm-repo", options={"use_llm": False, "use_lint": False}))
    assert code == 0, log
    assert res["ok"] and any(f["rule"].startswith("HR") for f in res["findings"])


def test_bio_on_ansible(job):
    res, log, code = run_engine("bio", job("bio", "ansible-repo", options={"fail_on": "high"}))
    assert code == 0, log
    assert res["metrics"]["checked_as"] == ["ansible"]
    assert res["metrics"]["gate"] == "FAIL"
    assert any(f["category"] for f in res["findings"])
    assert all(not f["file"].startswith("/") for f in res["findings"]), "paths should be relative"
    assert "bio/report.json" in res["artifacts"]


def test_bio_on_helm(job):
    res, log, code = run_engine("bio", job("bio", "helm-repo", options={"fail_on": "critical"}))
    assert code == 0, log
    assert res["metrics"]["checked_as"] == ["helm"]
    assert res["findings"], "a privileged chart with a plain-text password should have findings"


def test_bio_on_plain_manifests(job):
    res, log, code = run_engine("bio", job("bio", "mixed"))
    assert code == 0, log
    assert res["metrics"]["checked_as"] == ["openshift"]


@needs("fixplan")
def test_fixplan(job):
    res, log, code = run_engine(
        "fixplan", job("fixplan", "mixed", options={"use_llm": False, "use_lint": False, "goal": "run on OpenShift"})
    )
    assert code == 0, log
    assert res["plan"]["steps"], res
    step = res["plan"]["steps"][0]
    assert step["title"] and step["actions"]
    assert res["findings"]
    assert "--goal" in log


@needs("vulnboard")
def test_vulnboard_demo(job):
    res, log, code = run_engine("vulnboard", job("vulnboard", options={"demo": True}))
    assert code == 0, log
    assert res["metrics"]["totals"]["apps"] > 0
    assert res["findings"] and res["findings"][0]["rule"].startswith("CVE-")
    assert "base images" in res["summary"]


@needs("penlocal")
def test_pentest_demo(job):
    res, log, code = run_engine("pentest", job("pentest", options={"mode": "demo", "toolpack": "web"}))
    assert code == 0, log
    assert res["findings"] and res["metrics"]["mode"] == "demo"
    assert any(a.endswith("report.html") for a in res["artifacts"])
