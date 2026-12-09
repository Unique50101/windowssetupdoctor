# Distribution and release gates

This document describes release channels, not proof of publication. Add a link to the final listing only after a clean install succeeds.

| Channel | Artifact | Required before publication |
| --- | --- | --- |
| GitHub Releases | Windows x64/ARM64 ZIPs, matching VSIX files, SHA-256 checksums | Exact-commit CI, actual Windows runtime smoke test, and release tag |
| VS Code Marketplace | Platform-specific VSIX | Existing UniqueOSS publisher access, install and command smoke test |
| Open VSX | Platform-specific VSIX | Namespace and publisher agreement; verify VSCodium install |
| WinGet | Manifest pointing at final Windows ZIPs | Stable URL and SHA-256; submit to the community repository for review |
| Scoop | Manifest pointing at final Windows ZIPs | Verify clean install and upgrade in a bucket |
| Chocolatey | Community package | Maintainer account, verified install/upgrade, moderation |
| npm | Windows CLI and Node adapter | Authorized scope and npm publishing setup |
| PyPI | Optional Python API | Authorized project name and package publishing setup |
| PowerShell Gallery | Optional PowerShell module | Gallery account and verified install |
| GitHub Marketplace | Optional CI action | Test on Windows runners; separate Action listing if desired |
| Microsoft Store | Optional desktop package | Product packaged for Store and certified; the CLI/extension are not a native GUI |
| UniqueOSS project directory | Card and links to the verified assets | Website access and public release links |

## Maintainer sequence

1. Test the same revision in both the terminal and VS Code. Run a deliberate wrong-interpreter fixture as well as a clean control.
2. Build and archive immutable Windows binaries and platform-specific VSIX packages. Verify `SHA256SUMS.txt` and inspect the ZIP and VSIX contents.
3. Publish the GitHub Release. Download and run the **published** files on a clean Windows environment; verify that the version, architecture, and observed output match.
4. Publish and verify editor marketplaces independently. Submit Windows package manifests using the final URLs and hashes; a PR alone is not a published package.
5. Publish only ecosystem packages for which the artifact and installation were tested. Add the verified links to the README and the UniqueOSS website.
