"""Adapters whose tools need a forge, an index or a network: tested with fake tools
that check the command line and print what the real tool prints."""

import os

from conftest import run_engine


def path_with(bindir):
    return {"PATH": f"{bindir}{os.pathsep}{os.environ['PATH']}"}


def test_greenlight_no_push_by_default(job, fake_bin):
    bindir = fake_bin(
        "greenlight",
        """
echo "github:example/web#12: fixed -- 2 of 3 issues fixed and verified"
echo "  app/main.py: 2 issue(s), fixed"
echo "  app/db.py: 1 issue(s), risky"
""",
    )
    fake_bin("git", "")
    spec = job("greenlight", input={"kind": "pr", "forge": "github", "repo": "example/web", "number": 12})
    res, log, code = run_engine("greenlight", spec, env=path_with(bindir))
    assert code == 0, log
    args = (bindir / "greenlight.args").read_text()
    assert "--no-push" in args and "--push " not in args
    assert "pr --forge github --repo example/web --number 12" in args
    assert res["metrics"]["status"] == "fixed"
    assert "nothing pushed" in res["summary"]
    assert {f["file"] for f in res["findings"]} == {"app/main.py", "app/db.py"}


def test_greenlight_push_when_asked(job, fake_bin):
    bindir = fake_bin("greenlight", 'echo "gitlab:grp/app#3: fixed -- ok"')
    fake_bin("git", "")
    spec = job("greenlight", input={"kind": "pr", "forge": "gitlab", "repo": "grp/app", "number": 3}, options={"push": True})
    res, log, code = run_engine("greenlight", spec, env=path_with(bindir))
    assert code == 0, log
    assert "--push" in (bindir / "greenlight.args").read_text()
    assert "(pushed)" in res["summary"]


def test_greenlight_failure_is_reported(job, fake_bin):
    bindir = fake_bin("greenlight", 'echo "github:a/b#1: failed -- token has no access"; exit 1')
    fake_bin("git", "")
    spec = job("greenlight", input={"kind": "pr", "forge": "github", "repo": "a/b", "number": 1})
    res, _, code = run_engine("greenlight", spec, env=path_with(bindir))
    assert code == 1 and res["ok"] is False and "token has no access" in res["error"]


def test_lorekeeper_answer(job, fake_bin):
    bindir = fake_bin(
        "lorekeeper",
        """
echo "searching..." >&2
echo '{"answer": "Set the MTU to 9000 on the storage VLAN.", "sources": [{"source": "runbooks", "path": "net.md", "score": 0.8}]}'
""",
    )
    spec = job("lorekeeper", input={"kind": "question", "text": "What MTU for storage?"}, lang="fy", options={"top_k": "6"})
    res, log, code = run_engine("lorekeeper", spec, env=path_with(bindir))
    assert code == 0, log
    assert res["answer"].startswith("Set the MTU")
    assert res["sources"][0]["path"] == "net.md"
    args = (bindir / "lorekeeper.args").read_text()
    assert "ask --json" in args and "-k 6" in args and "Frysk" in args
    assert "answer.md" in res["artifacts"]


def test_lorekeeper_bad_output(job, fake_bin):
    bindir = fake_bin("lorekeeper", 'echo "not json"')
    spec = job("lorekeeper", input={"kind": "question", "text": "q"})
    res, _, code = run_engine("lorekeeper", spec, env=path_with(bindir))
    assert code == 1 and "no JSON answer" in res["error"]


def test_docpipe_writes_pages(job, fake_bin):
    # docpipe writes to ./site/docs/<lang>/<output> under its working directory
    bindir = fake_bin("docpipe", 'mkdir -p site/docs/de && echo "# Web" > site/docs/de/src.md')
    spec = job("docpipe", "helm-repo", lang="de", options={"fast": True})
    res, log, code = run_engine("docpipe", spec, env=path_with(bindir))
    assert code == 0, log
    args = (bindir / "docpipe.args").read_text()
    assert "--primary-lang de" in args and "--fast" in args and "--ollama http://127.0.0.1:9" in args
    assert res["metrics"]["pages"] == ["site/docs/de/src.md"]


def test_docpipe_no_pages_is_an_error(job, fake_bin):
    bindir = fake_bin("docpipe", "true")
    res, _, code = run_engine("docpipe", job("docpipe", "helm-repo"), env=path_with(bindir))
    assert code == 1 and "no pages" in res["error"]


def test_labscout(job, fake_bin):
    plan = (
        '{"plan": {"catalog_add": {"grafana": {}}}, "hosts": ['
        '{"ip": "192.168.1.10", "hostname": "grafana", "ports": [{"port": 3000}], '
        '"identity": {"app": "grafana", "display_name": "Grafana", "version": "11.2", "category": "monitoring", '
        '"source": "rule", "web_port": 3000, "scheme": "http", "health_path": "/api/health"}},'
        '{"ip": "192.168.1.11", "ports": [], "identity": null}]}'
    )
    bindir = fake_bin(
        "labscout",
        f"""
state=""
while [ $# -gt 0 ]; do [ "$1" = "--state-dir" ] && state="$2"; shift; done
mkdir -p "$state" && echo '{plan}' > "$state/plan.json" && echo "# report" > "$state/report.md"
""",
    )
    fake_bin("nmap", "")
    spec = job("labscout", input={"kind": "networks", "networks": ["192.168.1.0/24"]}, options={"use_llm": False})
    res, log, code = run_engine("labscout", spec, env=path_with(bindir))
    assert code == 0, log
    assert "--no-ai" in (bindir / "labscout.args").read_text()
    assert res["metrics"]["hosts"] == 2 and res["metrics"]["identified"] == 1
    grafana = res["findings"][0]
    assert grafana["rule"] == "grafana" and "Grafana 11.2" in grafana["message"]
    assert grafana["suggestion"] == "monitor http://192.168.1.10:3000/api/health"


def test_labscout_rejects_bad_network(job, fake_bin):
    bindir = fake_bin("labscout", "true")
    fake_bin("nmap", "")
    spec = job("labscout", input={"kind": "networks", "networks": ["not-a-net"]})
    res, _, code = run_engine("labscout", spec, env=path_with(bindir))
    assert code == 1 and res["ok"] is False


def test_pentest_run_needs_scope(job, fake_bin):
    bindir = fake_bin("penlocal", "true")
    res, _, code = run_engine("pentest", job("pentest", options={"mode": "run"}), env=path_with(bindir))
    assert code == 1 and "scope" in res["error"]


def test_pentest_run_never_auto_approves(job, fake_bin, tmp_path):
    scope = tmp_path / "scope.yaml"
    scope.write_text("in_scope: [192.168.1.50]\n")
    bindir = fake_bin(
        "penlocal",
        """
w=""; while [ $# -gt 0 ]; do [ "$1" = "--workdir" ] && w="$2"; shift; done
mkdir -p "$w/reports" && echo '{"findings": [], "chains": [], "summary": {"weighted_score": 0}}' > "$w/reports/report.json"
""",
    )
    spec = job("pentest", input={"kind": "scope", "path": str(scope)}, options={"mode": "run"})
    res, log, code = run_engine("pentest", spec, env=path_with(bindir))
    assert code == 0, log
    args = (bindir / "penlocal.args").read_text()
    assert args.startswith("run --scope") and "--auto-approve-risky" not in args
