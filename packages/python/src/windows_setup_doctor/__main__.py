"""Render reports and invoke the native scanner from a Python environment."""
from __future__ import annotations

import argparse
import json
import sys

from . import load_report, scan


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="windowssetupdoctorpy")
    sub = parser.add_subparsers(dest="command", required=True)
    saved = sub.add_parser("read", help="Print a validated saved report")
    saved.add_argument("report")
    run = sub.add_parser("scan", help="Run a trusted local Windows scanner")
    run.add_argument("--exe", help="Absolute path to the installed scanner")
    run.add_argument("--workspace", default=".")
    run.add_argument("--editor-python")
    run.add_argument("--redact", action="store_true", help="Omit local paths and project settings")
    args = parser.parse_args(argv)
    try:
        report = (
            load_report(args.report)
            if args.command == "read"
            else scan(args.workspace, executable=args.exe, editor_python=args.editor_python, redact=args.redact)
        )
    except (ValueError, OSError, RuntimeError) as error:
        # Keep terminal control characters and source paths from arbitrary parsing
        # errors out of CLI output. The exception remains available in the API.
        public = error if isinstance(error, RuntimeError) else "Input could not be read or is not a supported report. Check the arguments."
        print(str(public), file=sys.stderr)
        return 1
    print(json.dumps(report, ensure_ascii=True, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
