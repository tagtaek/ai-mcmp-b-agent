from __future__ import annotations

import argparse
import json
from pathlib import Path

from .service import optimize


def _load(path: str) -> dict:
    with Path(path).open(encoding="utf-8") as file:
        return json.load(file)


def main() -> None:
    parser = argparse.ArgumentParser(description="AI-MCMP B-part optimizer agent")
    parser.add_argument("--candidates", required=True, help="FeasibleCandidateSet JSON")
    parser.add_argument("--monitoring", required=True, help="MonitoringSnapshot JSON")
    parser.add_argument("--current", help="Optional current deployment JSON")
    parser.add_argument("--output", help="Write result to a file instead of stdout")
    args = parser.parse_args()

    result = optimize(
        _load(args.candidates),
        _load(args.monitoring),
        _load(args.current) if args.current else None,
    )
    rendered = json.dumps(result, ensure_ascii=False, indent=2) + "\n"
    if args.output:
        Path(args.output).write_text(rendered, encoding="utf-8")
    else:
        print(rendered, end="")

