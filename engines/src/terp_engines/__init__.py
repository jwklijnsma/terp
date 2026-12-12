"""terp engine adapters.

The Go core runs `python -m terp_engines <engine>` with a JSON job on stdin. The
adapter calls the original tool, and prints exactly one JSON result as the last line
on stdout. Everything else (tool output, progress) goes to stderr, which is the job log.
"""

from __future__ import annotations

import shutil
from collections.abc import Callable

from . import discover, fix, knowledge, review, security
from .common import Result, Spec

__version__ = "0.1.0"

ENGINES: dict[str, Callable[[Spec], Result]] = {
    "ansible": review.ansible,
    "helm": review.helm,
    "bio": review.bio,
    "fixplan": fix.fixplan,
    "greenlight": fix.greenlight,
    "docpipe": knowledge.docpipe,
    "lorekeeper": knowledge.lorekeeper,
    "vulnboard": security.vulnboard,
    "pentest": security.pentest,
    "labscout": discover.labscout,
}

# What each engine needs on PATH to run at all. Optional helpers (ansible-lint, helm,
# trivy) are not listed: without them the engine still runs, with fewer checks.
REQUIRED: dict[str, list[str]] = {
    "ansible": ["ansreview"],
    "helm": ["helmreview"],
    "bio": [],
    "fixplan": ["fixplan"],
    "greenlight": ["greenlight", "git"],
    "docpipe": ["docpipe"],
    "lorekeeper": ["lorekeeper"],
    "vulnboard": ["vulnboard"],
    "pentest": ["penlocal"],
    "labscout": ["labscout", "nmap"],
}


def doctor() -> dict[str, str]:
    """Per engine: "ok", or why it can't run here."""
    status: dict[str, str] = {}
    for name, bins in REQUIRED.items():
        missing = [b for b in bins if shutil.which(b) is None]
        status[name] = "ok" if not missing else f"{', '.join(missing)} is not installed"
    try:
        import yaml  # noqa: F401  (the BIO check needs PyYAML)
    except ImportError:
        status["bio"] = "PyYAML is not installed"
    return status
