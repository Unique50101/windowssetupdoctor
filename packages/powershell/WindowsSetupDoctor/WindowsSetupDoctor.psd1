@{
    RootModule = 'WindowsSetupDoctor.psm1'
    ModuleVersion = '1.0.0'
    GUID = 'a3d86547-7dd0-495e-8456-7d77e0af8f4d'
    Author = 'UniqueOSS'
    CompanyName = 'UniqueOSS'
    Copyright = '(c) UniqueOSS contributors. MIT.'
    Description = 'Run the local read-only Windows Setup Doctor scanner and emit its structured report.'
    PowerShellVersion = '7.2'
    CompatiblePSEditions = @('Core')
    FunctionsToExport = @('Invoke-WindowsSetupDoctor', 'Read-WindowsSetupDoctorReport')
    CmdletsToExport = @()
    VariablesToExport = @()
    AliasesToExport = @()
    PrivateData = @{
        PSData = @{
            Tags = @('Windows', 'Diagnostics', 'Development', 'VSCode')
            ProjectUri = 'https://github.com/uniqueopensource/windowssetupdoctor'
            LicenseUri = 'https://github.com/uniqueopensource/windowssetupdoctor/blob/main/LICENSE'
        }
    }
}
