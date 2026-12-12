"""python -m terp_engines <engine>   (job JSON on stdin, result JSON on stdout)
python -m terp_engines --doctor    (which engines can run here, as JSON)
python -m terp_engines --list      (engine names)"""

from __future__ import annotations

import json
import os
import sys
import traceback

from . import ENGINES, doctor
from .common import EngineError, Result, Spec


def _emit(result: Result) -> None:
    sys.stdout.write("\n" + result.to_json() + "\n")
    sys.stdout.flush()


def _venv_on_path() -> None:
    """The tools are installed next to this interpreter (a venv). Make sure they are
    found, also when terp starts the venv's python without activating the venv."""
    bindir = os.path.dirname(sys.executable)
    parts = os.environ.get("PATH", "").split(os.pathsep)
    if bindir and bindir not in parts:
        os.environ["PATH"] = os.pathsep.join([bindir, *[p for p in parts if p]])


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    _venv_on_path()
    if not argv or argv[0] in ("-h", "--help"):
        print(__doc__)
        return 0
    if argv[0] == "--doctor":
        print(json.dumps(doctor()))
        return 0
    if argv[0] == "--list":
        print("\n".join(ENGINES))
        return 0

    name = argv[0]
    fn = ENGINES.get(name)
    if fn is None:
        _emit(Result(ok=False, error=f"unknown engine {name!r}"))
        return 2
    try:
        data = json.loads(sys.stdin.read() or "{}")
        data.setdefault("engine", name)
        spec = Spec.from_json(data)
        spec.out_dir.mkdir(parents=True, exist_ok=True)
        result = fn(spec)
    except EngineError as e:
        _emit(Result(ok=False, error=str(e)))
        return 1
    except Exception as e:  # an adapter bug: keep the trace in the log, report cleanly
        traceback.print_exc(file=sys.stderr)
        _emit(Result(ok=False, error=f"{type(e).__name__}: {e}"))
        return 1
    _emit(result)
    return 0 if result.ok else 1


if __name__ == "__main__":
    sys.exit(main())
