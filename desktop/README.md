# Windows Setup Doctor desktop

The standalone desktop app wraps the same read-only CLI used by the extension. It uses native Win32 controls and Go. There is no browser shell, web dashboard, account, network dependency, or automatic change to the machine.

## Build and try it

Use a Windows development shell at the repository root. Set `GOARCH` to `arm64` for ARM64 (both executables must use the same target).

```powershell
New-Item -ItemType Directory -Force desktop/build/portable | Out-Null
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags '-H=windowsgui -s -w' -o desktop/build/portable/WindowsSetupDoctorApp.exe ./desktop
go build -trimpath -ldflags '-s -w -X main.version=1.0.0' -o desktop/build/portable/windowssetupdoctor.exe ./cmd/windows-setup-doctor
& ./desktop/build/portable/WindowsSetupDoctorApp.exe
```

Keep the two files together. Browse to a project on a local drive and use **Scan setup**. Hide private paths is on by default. Clear it if you need to see the exact local paths. Results are selectable text; review them before sharing. The app sees its own process environment, not an already open shell's aliases or an editor's selected interpreter. Scan from an active shell or trusted VS Code project to inspect those contexts instead.

## Store packaging

The files under `store/` are a local recipe and template, not a Store listing. Before publishing:

1. Use the organization's authenticated Microsoft Partner Center account to reserve **Windows Setup Doctor**. On its **Product identity** page, obtain the exact package **Name**, **Publisher**, and **Publisher display name**. Do not publish with placeholder values.
2. On Windows with Go and the Windows SDK's `MakeAppx.exe` in PATH, run the pack script. It builds the GUI and scanner for the chosen architecture, prepares the final manifest, and runs `MakeAppx` to create an unsigned MSIX. `-PrepareOnly` stages the inputs without attempting MSIX creation and works on Linux as well.

   ```powershell
   ./desktop/store/Pack.ps1 -IdentityName $packageIdentityName -Publisher $publisherId `
     -PublisherDisplayName $publisherDisplayName -Version 1.0.0.0 -Architecture x64
   ```

3. Test scanning, interrupted scans, a folder containing spaces, path hiding, high-DPI layout, and missing-helper handling on Windows. If supporting ARM64, repeat OS-level tests on that architecture. Validate the packaged app with the Windows App Certification Kit. For early Windows sideload testing, use an approved development signing process.
4. Complete the Store description, categories, privacy disclosures, screenshots, support link, and required capability justification. A Win32 application with a full-trust entry point is used to read a user-selected local project and spawn the included command-line scanner; the application itself does not request administrator elevation or send scan results anywhere.
5. Submit the verified MSIX package through Partner Center for certification; Microsoft signs an accepted Store MSIX. Mark the channel published only after its listing and install are verified.

References: [Microsoft Store readiness checklist](https://learn.microsoft.com/en-us/windows/apps/publish/store-readiness-checklist), [MSIX package components](https://learn.microsoft.com/en-us/windows/msix/desktop/desktop-to-uwp-manual-conversion), and [Microsoft Store code signing](https://learn.microsoft.com/en-us/windows/msix/package/sign-msix-package-guide).

The Store's logo assets and the icon embedded in the desktop window are derived from the project logo. `python desktop/store/generate_assets.py` regenerates them with Pillow.
