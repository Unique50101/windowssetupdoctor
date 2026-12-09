# Windows Setup Doctor PowerShell module

Run an installed, trusted copy of `windowssetupdoctor.exe` from PowerShell 7.2 or later, or read saved reports without the executable. The module does not modify PATH, install the scanner, or send its reports anywhere.

```powershell
Import-Module ./WindowsSetupDoctor/WindowsSetupDoctor.psd1
$report = Invoke-WindowsSetupDoctor -Workspace . -Executable 'C:\Tools\windowssetupdoctor.exe'
$report.findings | Format-Table severity,title,fix
Read-WindowsSetupDoctorReport -LiteralPath ./doctor.json
```

To validate locally, first use `Test-ModuleManifest ./WindowsSetupDoctor/WindowsSetupDoctor.psd1` and then import the module. Before publishing, run the module against the native CLI on Windows. Gallery publishing requires an authorized publisher and the standard PowerShell Gallery `Publish-Module` process. No credentials are required to run the module.
