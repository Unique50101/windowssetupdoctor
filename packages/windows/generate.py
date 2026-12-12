"""Generate Windows manager submissions from the exact release ZIP files."""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import re
import stat
import struct
import zipfile

REPO = "https://github.com/Unique50101/windowssetupdoctor"
EXE = "windowssetupdoctor.exe"
ID = "UniqueOSS.WindowsSetupDoctor"
NAME = "Windows Setup Doctor"
DESCRIPTION = "Read-only diagnostics for Python and Node.js setup problems on Windows."
TAGS = ("windows", "diagnostics", "python", "nodejs", "vscode")
SCHEMA = "1.9.0"


def check_zip(path: Path, machine: int) -> None:
    with zipfile.ZipFile(path) as archive:
        seen: set[str] = set()
        for info in archive.infolist():
            name = info.filename
            parts = PurePosixPath(name).parts
            if (
                not parts or name.startswith("/") or "\\" in name or ":" in name
                or ".." in parts or stat.S_ISLNK(info.external_attr >> 16)
                or name.casefold() in seen
            ):
                raise ValueError(f"Unexpected or duplicate archive member in {path.name}.")
            seen.add(name.casefold())
        if EXE not in archive.namelist():
            raise ValueError(f"{path.name} must contain {EXE} at its root.")
        with archive.open(EXE) as binary:
            header = binary.read(65536)
            if len(header) < 64 or not header.startswith(b"MZ"):
                raise ValueError(f"No Windows PE executable found in {path.name}.")
            offset = struct.unpack_from("<I", header, 0x3C)[0]
            if offset < 64 or offset + 6 > len(header) or header[offset:offset + 4] != b"PE\x00\x00":
                raise ValueError(f"Invalid PE header in {path.name}.")
            if struct.unpack_from("<H", header, offset + 4)[0] != machine:
                raise ValueError(f"Windows executable has the wrong architecture in {path.name}.")


def archive_details(path: Path, machine: int, base: str) -> dict[str, str]:
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]{0,127}\.zip", path.name):
        raise ValueError("An archive name must be a simple GitHub release asset filename.")
    check_zip(path, machine)
    with path.open("rb") as handle:
        sha = hashlib.file_digest(handle, "sha256").hexdigest() if hasattr(hashlib, "file_digest") else _sha256(handle)
    return {"url": base + "/" + path.name, "hash": sha}


def _sha256(handle) -> str:
    digest = hashlib.sha256()
    for chunk in iter(lambda: handle.read(1048576), b""):
        digest.update(chunk)
    return digest.hexdigest()


def write_winget(out: Path, version: str, archives: dict[str, dict[str, str]]) -> None:
    directory = out / "winget" / "manifests" / "u" / "UniqueOSS" / "WindowsSetupDoctor" / version
    directory.mkdir(parents=True, exist_ok=True)
    q = json.dumps

    def emit(category: str, filename: str, fields: str) -> None:
        content = (
            f"# yaml-language-server: $schema=https://aka.ms/winget-manifest.{category}.{SCHEMA}.schema.json\n"
            f"PackageIdentifier: {q(ID)}\nPackageVersion: {q(version)}\n"
            f"{fields}ManifestType: {category}\nManifestVersion: {q(SCHEMA)}\n"
        )
        (directory / filename).write_text(content, encoding="utf-8")

    emit("version", f"{ID}.yaml", "DefaultLocale: en-US\n")
    emit(
        "defaultLocale", f"{ID}.locale.en-US.yaml",
        f"PackageLocale: en-US\nPublisher: UniqueOSS\nPublisherUrl: {REPO}\n"
        f"PublisherSupportUrl: {REPO}/issues\nPackageName: {q(NAME)}\nPackageUrl: {REPO}\n"
        f"License: MIT\nLicenseUrl: {REPO}/blob/v{version}/LICENSE\nShortDescription: {q(DESCRIPTION)}\n"
        f"Tags:\n" + "".join(f"  - {tag}\n" for tag in TAGS),
    )
    fields = (
        "InstallerType: zip\nNestedInstallerType: portable\nNestedInstallerFiles:\n"
        f"  - RelativeFilePath: {q(EXE)}\n    PortableCommandAlias: windowssetupdoctor\n"
        "Commands:\n  - windowssetupdoctor\nInstallers:\n"
    )
    for arch, entry in archives.items():
        fields += (
            f"  - Architecture: {arch}\n    InstallerUrl: {q(entry['url'])}\n"
            f"    InstallerSha256: {entry['hash'].upper()}\n"
        )
    emit("installer", f"{ID}.installer.yaml", fields)


def write_scoop(out: Path, version: str, archives: dict[str, dict[str, str]]) -> None:
    target = out / "scoop" / "bucket" / "windowssetupdoctor.json"
    target.parent.mkdir(parents=True, exist_ok=True)
    manifest = {
        "version": version,
        "description": DESCRIPTION,
        "homepage": REPO,
        "license": "MIT",
        "architecture": {"64bit": archives["x64"], "arm64": archives["arm64"]},
        "bin": EXE,
    }
    target.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")


def write_chocolatey(
    out: Path, version: str, archives: dict[str, dict[str, str]], source_ref: str,
) -> None:
    directory = out / "chocolatey"
    tools = directory / "tools"
    tools.mkdir(parents=True, exist_ok=True)
    metadata = f"""<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2015/06/nuspec.xsd">
  <metadata>
    <id>windowssetupdoctor</id>
    <version>{version}</version>
    <title>{NAME}</title>
    <authors>UniqueOSS</authors>
    <owners>UniqueOSS</owners>
    <licenseUrl>{REPO}/blob/v{version}/LICENSE</licenseUrl>
    <projectUrl>{REPO}</projectUrl>
    <packageSourceUrl>{REPO}/tree/{source_ref}/packages/windows</packageSourceUrl>
    <projectSourceUrl>{REPO}</projectSourceUrl>
    <bugTrackerUrl>{REPO}/issues</bugTrackerUrl>
    <requireLicenseAcceptance>false</requireLicenseAcceptance>
    <summary>{DESCRIPTION}</summary>
    <description>{DESCRIPTION} Reports findings without applying fixes or transmitting data.</description>
    <tags>{' '.join(TAGS)}</tags>
  </metadata>
  <files>
    <file src="tools\\**" target="tools" />
  </files>
</package>
"""
    (directory / "windowssetupdoctor.nuspec").write_text(metadata, encoding="utf-8")
    # Chocolatey's validator examines download call sites. Pair each literal URL
    # with its literal digest instead of resolving them through branch variables.
    install_zip = (
        "Install-ChocolateyZipPackage -PackageName 'windowssetupdoctor' -Url '{url}' "
        "-Checksum '{hash}' -ChecksumType 'sha256' -UnzipLocation $destination"
    )
    content = f"""$ErrorActionPreference = 'Stop'
# Chocolatey can invoke x64 PowerShell on Windows on Arm. Query the Windows
# processor provider rather than trusting the emulated process environment.
if (-not [Environment]::Is64BitOperatingSystem) {{
    throw 'Windows Setup Doctor requires 64-bit Windows.'
}}
$platformArchitectures = @(Get-CimInstance -ClassName Win32_Processor -Property Architecture |
    Select-Object -ExpandProperty Architecture -Unique)
if ($platformArchitectures.Count -ne 1) {{
    throw 'Could not identify a single native Windows processor architecture.'
}}
$destination = Split-Path -Parent $MyInvocation.MyCommand.Definition
switch ($platformArchitectures[0]) {{
    9 {{
        {install_zip.format_map(archives["x64"])}
    }}
    12 {{
        {install_zip.format_map(archives["arm64"])}
    }}
    default {{ throw 'Windows Setup Doctor requires x64 or Arm64 Windows.' }}
}}
"""
    (tools / "chocolateyinstall.ps1").write_text(content, encoding="utf-8")


def generate(
    version: str, x64_zip: Path, arm64_zip: Path, out: Path,
    chocolatey_source_sha: str | None = None,
) -> None:
    if not re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", version):
        raise ValueError("Use a stable version in MAJOR.MINOR.PATCH format.")
    if chocolatey_source_sha is not None and not re.fullmatch(r"[0-9a-f]{40}", chocolatey_source_sha):
        raise ValueError("The Chocolatey source revision must be a full lowercase Git commit SHA.")
    if x64_zip.name.casefold() == arm64_zip.name.casefold():
        raise ValueError("The two architectures must use distinct asset names.")
    base = REPO + "/releases/download/v" + version
    archives = {
        "x64": archive_details(x64_zip, 0x8664, base),
        "arm64": archive_details(arm64_zip, 0xAA64, base),
    }
    write_winget(out, version, archives)
    write_scoop(out, version, archives)
    write_chocolatey(out, version, archives, chocolatey_source_sha or "v" + version)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--x64-zip", type=Path, required=True)
    parser.add_argument("--arm64-zip", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument(
        "--chocolatey-source-sha", help="Keep the package source link pinned to the generator used.",
    )
    opts = parser.parse_args()
    try:
        generate(opts.version, opts.x64_zip, opts.arm64_zip, opts.out, opts.chocolatey_source_sha)
    except (ValueError, OSError, zipfile.BadZipFile) as error:
        parser.exit(2, f"Cannot generate manifests: {error}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
