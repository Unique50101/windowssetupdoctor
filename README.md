# Windows Setup Doctor

<img src="extension/media/icon.png" width="96" height="96" alt="Windows Setup Doctor logo">

**Find out why your project won't start on Windows, before changing your machine.**

Windows Setup Doctor compares the project requirements with the Python, pip, Node, and npm that are visible to the current process. When VS Code exposes a selected Python interpreter, the extension can compare it with the extension host's PATH. Running the standalone executable from PowerShell examines that shell's inherited environment instead.

For example, a virtual environment picked in the editor and a different Python found on PATH can explain why a package shows up in one place and not the other. The report shows what it actually found and suggests what to check next.

**First time here?** Follow the [VS Code and PowerShell troubleshooting walkthrough](https://dev.to/kphanindrareddy/when-vs-code-and-powershell-use-different-python-interpreters-on-windows-4ola). If you try the tool, share what it caught or missed in the [1.0.0 feedback thread](https://github.com/uniqueopensource/windowssetupdoctor/discussions/1).

## Use it

- **VS Code:** install [Windows Setup Doctor from the VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=uniqueoss.windowssetupdoctor) (x64 or ARM64), then open a trusted local folder and run **Windows Setup Doctor: Scan Setup** from the command palette. The VSIX is also available on GitHub.
- **PowerShell:** extract the Windows ZIP for your processor. Open the project folder and run the executable by its full path; it does not require Python or Node.

```powershell
& "C:\Tools\windowssetupdoctor.exe" scan --workspace .
& "C:\Tools\windowssetupdoctor.exe" scan --workspace . --format json --redact
```

The same ZIP includes `WindowsSetupDoctorApp.exe`. Keep it beside the CLI and double-click it for the [desktop interface](desktop/README.md).

- **npm:** install the [published Node adapter and Windows CLI](https://www.npmjs.com/package/@unique50101/windowssetupdoctor) with `npm install -g @unique50101/windowssetupdoctor`. The bundled scanner supports Windows x64 and ARM64.
- **Open VSX:** the Windows x64 and ARM64 builds of 1.0.0 have been submitted and are awaiting publisher namespace verification. Use the VS Code Marketplace or the GitHub VSIX downloads in the meantime.
- **PyPI:** install the [Python adapter](https://pypi.org/project/windowssetupdoctor/) with `python -m pip install windowssetupdoctor`. To run a scan, supply a trusted native Windows executable separately.
- **PowerShell Gallery:** install the [PowerShell 7.2+ module](https://www.powershellgallery.com/packages/WindowsSetupDoctor/1.0.0) with `Install-Module -Name WindowsSetupDoctor -RequiredVersion 1.0.0 -Scope CurrentUser`. To scan, supply the trusted native Windows executable separately.
- **Scoop:** add the public UniqueOSS bucket with `scoop bucket add uniqueossdoctor https://github.com/uniqueopensource/windowssetupdoctor` and install with `scoop install uniqueossdoctor/windowssetupdoctor`.

[Download the stable 1.0.0 release](https://github.com/uniqueopensource/windowssetupdoctor/releases/tag/v1.0.0) or see the [distribution guide](docs/distribution.md). The [WinGet submission](https://github.com/microsoft/winget-pkgs/pull/501643) is under review.

## What to expect

- Read-only checks, plain text and versioned JSON output.
- Project requirements and executable locations with diagnostic suggestions, not automatic repair.
- PowerShell's command aliases and functions cannot generally be determined from another process. An extension-host result is not proof of the interpreter an existing terminal uses.
- Version information is file evidence where available. Finding an executable on PATH does not show that it can start.
- No telemetry, network API, registry edits, changes to project files, or execution of project binaries. Reports can expose local paths unless redacted. Review even redacted reports before sharing.

## Build and test

With Go and Node installed (build tools only):

```powershell
go test ./...
go build -trimpath -o windowssetupdoctor.exe ./cmd/windows-setup-doctor
node --test extension/test/extension.test.js
```

The executable targets local Windows machines. A non-Windows build is useful for testing and is not a supported Windows diagnosis. [Release process and verification](docs/distribution.md) covers Windows validation and packaging.

## Project

Maintained by [UniqueOSS](https://uniqueoss.com/). [Report a problem](https://github.com/uniqueopensource/windowssetupdoctor/issues) with a redacted report and the Windows, VS Code, and tool versions you tested. Licensed under the [MIT License](LICENSE).

## Use in GitHub Actions

On a Windows runner, after checking out the project, use the [GitHub Marketplace Action](https://github.com/marketplace/actions/windows-setup-doctor-by-uniqueoss) with redacted output.

```yaml
- uses: uniqueopensource/windowssetupdoctor@v1.0.0
  id: setup-doctor
  with:
    fail-on: warning
```

The optional `report` output is a path to a JSON file on the runner, not a public link.
