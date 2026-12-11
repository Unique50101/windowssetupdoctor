# Windows Setup Doctor

**Find the mismatch between your Windows project, VS Code, and installed developer tools.**

Open a local folder on Windows and run **Windows Setup Doctor: Scan Setup** from the Command Palette. The extension runs its bundled, native scanner and shows explanations and suggested next steps in a report tab. Use **Windows Setup Doctor: Show Diagnostic Log** for a selectable plain-text report.

The scan looks at the VS Code extension host environment, which can differ from the environment of an already-open PowerShell terminal. Run the standalone command in that terminal if you want to check its PATH. If the Microsoft Python extension is active and reports a local selection, the report also compares that selection. Otherwise the editor selection is explicitly marked unconfirmed.

- Diagnostic files are read locally; the extension has no telemetry or network client.
- The extension does not change settings, install tools, or run project scripts.
- Local Windows folders only. No WSL, SSH, dev containers, or Restricted Mode scans.
- Use the Windows x64 or Arm64 release that matches your editor installation.

## Development

From the repository root, run the native Go build for the target architecture and stage the binary as **extension/bin/windowssetupdoctor.exe**. The binary must be built from this release's source; never substitute a binary from another release. From **extension**, run **npm test** and package with **npx @vscode/vsce package --target win32-x64 --no-dependencies** or the equivalent **win32-arm64** target. A Windows Extension Development Host and the correctly staged binary are needed for live editor verification.

License: MIT · [Source, release assets, and issues](https://github.com/uniqueopensource/windowssetupdoctor)
