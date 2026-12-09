"""Read diagnostic reports or run an explicitly trusted native scanner."""
from __future__ import annotations

import json
import os
from pathlib import Path
import stat
import re
import subprocess
from typing import TypedDict

__all__ = ["Finding", "Report", "load_report", "parse_report", "resolve_executable", "scan"]

_LIMIT = 4 * 1024 * 1024


class Finding(TypedDict):
    code: str
    severity: str
    title: str
    detail: str
    fix: str


class Report(TypedDict):
    schemaVersion: int
    platform: str
    workspace: str
    findings: list[Finding]


def parse_report(value: str | bytes) -> Report:
    """Validate a schema-1 report. Extra fields are preserved."""
    if isinstance(value, bytes):
        if len(value) > _LIMIT:
            raise ValueError("Expected a Windows Setup Doctor report under 4 MiB.")
        text = value.decode("utf-8-sig")
    elif isinstance(value, str) and len(value.encode("utf-8")) <= _LIMIT:
        text = value.removeprefix("\ufeff")
    else:
        raise ValueError("Expected a Windows Setup Doctor report under 4 MiB.")
    report = json.loads(text)
    if (
        not isinstance(report, dict)
        or type(report.get("schemaVersion")) is not int
        or report.get("schemaVersion") != 1
        or not isinstance(report.get("workspace"), str)
        or not isinstance(report.get("platform"), str)
        or not isinstance(report.get("findings"), list)
        or not all(
            isinstance(finding, dict)
            and all(isinstance(finding.get(k), str) for k in ("code", "severity", "title", "detail", "fix"))
            for finding in report["findings"]
        )
    ):
        raise ValueError("Not a supported Windows Setup Doctor report (schema 1).")
    return report


def load_report(path: str | os.PathLike[str]) -> Report:
    """Read a bounded local report file."""
    flags = os.O_RDONLY | getattr(os, "O_NONBLOCK", 0) | getattr(os, "O_BINARY", 0)
    fd = os.open(path, flags)
    with os.fdopen(fd, "rb") as handle:
        if not stat.S_ISREG(os.fstat(handle.fileno()).st_mode):
            raise ValueError("The report must be a regular file.")
        return parse_report(handle.read(_LIMIT + 1))


def _local_drive(path: Path) -> bool:
    return re.match(r"^[a-z]:[\\/]", str(path), re.I) is not None


def resolve_executable(
    executable: str | os.PathLike[str] | None = None,
    *,
    workspace: str | os.PathLike[str] = ".",
) -> Path:
    """Use an explicit trusted binary, or a local installed executable on Windows."""
    if executable is not None:
        file = Path(executable)
        if not file.is_absolute() or not file.is_file():
            raise ValueError("Pass an absolute path to an installed, trusted scanner executable.")
        if os.name == "nt" and file.suffix.lower() != ".exe":
            raise ValueError("Pass the native .exe, not a command wrapper.")
        return file
    if os.name != "nt":
        raise ValueError("The native scanner requires Windows. To read a portable report, use load_report().")
    import platform
    arch = {"AMD64": "x64", "ARM64": "arm64"}.get(platform.machine().upper())
    if arch:
        vendor = Path(__file__).with_name("native") / f"win-{arch}" / "windowssetupdoctor.exe"
        if vendor.is_file():
            return vendor
    cwd, selected = Path.cwd().resolve(), Path(workspace).resolve()
    for part in os.environ.get("PATH", "").split(os.pathsep)[:128]:
        path_dir = Path(part)
        if not _local_drive(path_dir):
            continue
        candidate = path_dir / "windowssetupdoctor.exe"
        try:
            actual = candidate.resolve(strict=True)
        except (OSError, RuntimeError):
            continue
        if not _local_drive(actual) or any(
            item.is_relative_to(root)
            for item in (candidate, actual)
            for root in (cwd, selected)
        ):
            continue
        if actual.is_file():
            return actual
    raise ValueError("The scanner was not found on the local Windows PATH. Pass the absolute installed .exe path.")


def scan(
    workspace: str | os.PathLike[str] = ".",
    *,
    executable: str | os.PathLike[str] | None = None,
    editor_python: str | os.PathLike[str] | None = None,
    redact: bool = False,
    timeout: float = 30,
) -> Report:
    """Run the supplied trusted scanner without a shell."""
    file = resolve_executable(executable, workspace=workspace)
    if not 0 < timeout <= 120:
        raise ValueError("Timeout must be greater than zero and at most 120 seconds.")
    args = [str(file), "scan", "--workspace", str(Path(workspace).absolute()), "--format", "json"]
    if editor_python is not None:
        editor = Path(editor_python)
        if not editor.is_absolute():
            raise ValueError("Expected an absolute editor Python path.")
        args.extend(("--editor-python", str(editor)))
    if redact:
        args.append("--redact")
    try:
        result = subprocess.run(
            args,
            cwd=file.parent,
            shell=False,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            timeout=timeout,
            check=True,
        )
    except (OSError, subprocess.SubprocessError) as error:
        code = error.returncode if isinstance(error, subprocess.CalledProcessError) else None
        suffix = f" (exit {code})" if code is not None else ""
        raise RuntimeError(f"Native scan did not complete{suffix}. Run the trusted scanner directly for details.") from None
    return parse_report(result.stdout)
