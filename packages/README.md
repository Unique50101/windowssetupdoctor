# Optional ecosystem packages

These wrappers all use the same native CLI and schema. They do not change system settings or fetch executable code at install time. The native Windows ZIP is the right choice if a broken Python/Node installation is the problem.

| Channel | Package or source | Responsibility |
| --- | --- | --- |
| npm | `@unique50101/windowssetupdoctor` | Node API, read-only report reader, native CLI wrapper |
| PyPI | `windowssetupdoctor` | Python report reader, Python SDK, optional local native CLI wrapper |
| PowerShell Gallery | `WindowsSetupDoctor` | PowerShell 7.2+ module for reading reports and invoking an explicitly selected scanner |
| WinGet, Scoop, Chocolatey | [Windows manifests](windows/README.md) | Install the native Windows ZIP using the corresponding manager |

## Prepare the distribution files

1. Download the immutable x64 and ARM64 ZIPs and their SHA-256 file from the actual tagged GitHub release. Verify the hashes and test the native binaries before publication.
2. For npm, stage the approved binaries as `packages/npm/native/win-x64/windowssetupdoctor.exe` and `packages/npm/native/win-arm64/windowssetupdoctor.exe`. Do not commit them. Run `npm test` and `npm pack` from `packages/npm`. Inspect the archive for both binaries and check a local install on Windows.
3. For Python, build from `packages/python` with `python -m build`. Test the wheel in a clean virtual environment. The Python wheel does not require a bundled executable to read reports.
4. For PowerShell, validate the module using `pwsh -NoProfile -File packages/powershell/test.ps1` from the repository root. On Windows, pass `-NativeExecutable` with the absolute path to the released executable for the native smoke test.
5. Generate Windows package-manager files with the exact finalized ZIPs using the instructions in [Windows manifests](windows/README.md).

Publishing each channel requires the correct publisher account and any platform-specific validation or acceptance. Successfully generating a file does not mean it is visible in a registry.
