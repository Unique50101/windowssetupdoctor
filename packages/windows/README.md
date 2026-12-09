# Windows package-manager submissions

Use this generator only with the actual Windows x64 and ARM64 release ZIPs, preferably downloaded from the public GitHub Release. The ZIPs must have different file names and each contain `windowssetupdoctor.exe` at the archive root. The generator checks the Windows executable architecture and computes the ZIP SHA-256 locally. It does not upload or submit anything.

```text
python packages/windows/generate.py --version 1.0.0 --x64-zip <downloaded-x64.zip> --arm64-zip <downloaded-arm64.zip> --out package-manifests
```

- **WinGet:** Validate the generated manifest directory with the latest Windows client, test install/run/upgrade/uninstall on both supported architectures, and submit the directory at that exact path to the [community repository](https://github.com/microsoft/winget-pkgs). A generated folder or open PR is not a listing.
- **Scoop:** Test the generated `bucket/windowssetupdoctor.json` in a temporary bucket, including cleanup/upgrade and both architectures. Submit to the appropriate Scoop bucket or publish a maintained UniqueOSS bucket. No custom install script is required by this manifest.
- **Chocolatey:** In the generated Chocolatey folder, use `choco pack` with the generated nuspec. Test a local install, upgrade, and uninstall, then submit the resulting package to the community repository using the authorized publisher account. The install script selects one stable URL and verifies its SHA-256.

The portable ZIP, npm adapter, Python SDK and PowerShell module are separate deliverables. None implies publication of a Microsoft Store app.
