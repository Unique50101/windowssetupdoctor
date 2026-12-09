Set-StrictMode -Version Latest

function ConvertFrom-WsdReport {
    param([Parameter(Mandatory)][string] $Json)
    if ([Text.Encoding]::UTF8.GetByteCount($Json) -gt 4MB) {
        throw 'This report exceeds 4 MiB.'
    }
    try {
        $report = $Json.TrimStart([char]0xFEFF) | ConvertFrom-Json -AsHashtable -ErrorAction Stop
    } catch {
        throw 'The report is not valid JSON.'
    }
    if ($report -isnot [System.Collections.IDictionary] -or
        ($report['schemaVersion'] -isnot [long] -and $report['schemaVersion'] -isnot [int]) -or
        $report['schemaVersion'] -ne 1 -or
        $report['workspace'] -isnot [string] -or
        $report['platform'] -isnot [string] -or
        $report['findings'] -isnot [array]) {
        throw 'Not a supported Windows Setup Doctor report (schema 1).'
    }
    foreach ($finding in $report['findings']) {
        if ($finding -isnot [System.Collections.IDictionary]) {
            throw 'The report has a malformed finding.'
        }
        foreach ($key in @('code', 'severity', 'title', 'detail', 'fix')) {
            if ($finding[$key] -isnot [string]) {
                throw 'The report has a malformed finding.'
            }
        }
    }
    return $report
}

function Read-WindowsSetupDoctorReport {
    <#
    .SYNOPSIS
    Reads a saved Windows Setup Doctor JSON report.
    .DESCRIPTION
    Validates the report locally without invoking a scanner or making changes.
    .PARAMETER LiteralPath
    Path to the saved JSON file.
    #>
    [CmdletBinding()]
    param([Parameter(Mandatory)][string] $LiteralPath)
    $item = Get-Item -LiteralPath $LiteralPath -ErrorAction Stop
    if ($item -isnot [IO.FileInfo] -or $item.Length -gt 4MB) {
        throw 'Select a report file under 4 MiB.'
    }
    $stream = [IO.File]::OpenRead($item.FullName)
    try {
        $reader = [IO.StreamReader]::new($stream)
        try {
            $buffer = [char[]]::new(4MB + 1)
            $count = $reader.ReadBlock($buffer, 0, $buffer.Length)
            if ($count -gt 4MB) {
                throw 'This report exceeds 4 MiB.'
            }
            $text = [string]::new($buffer, 0, $count)
        } finally {
            $reader.Dispose()
        }
    } finally {
        $stream.Dispose()
    }
    return ConvertFrom-WsdReport -Json $text
}

function Invoke-WindowsSetupDoctor {
    <#
    .SYNOPSIS
    Runs the installed native Windows Setup Doctor scanner in read-only mode.
    .DESCRIPTION
    Uses the absolute executable path supplied by the caller. For longer-term
    setup, install the native Windows tool first. Do not pass an untrusted executable.
    .PARAMETER Executable
    Absolute path to a trusted native windowssetupdoctor.exe file.
    .PARAMETER Workspace
    Workspace directory to inspect. Defaults to the current folder.
    .PARAMETER EditorPython
    Optional absolute selected Python interpreter path; the scanner does not launch it.
    .PARAMETER Redact
    Omit local paths and project configuration from a shareable report.
    .PARAMETER TimeoutSeconds
    Maximum runtime, from 1 to 120 seconds. Default: 30 seconds.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][ValidateNotNullOrEmpty()][string] $Executable,
        [string] $Workspace = '.',
        [string] $EditorPython,
        [switch] $Redact,
        [ValidateRange(1, 120)][int] $TimeoutSeconds = 30
    )
    if (-not $IsWindows) {
        throw 'Native scanning requires Windows. Read-WindowsSetupDoctorReport works on all PowerShell 7.2+ platforms.'
    }
    if ($Executable -notmatch '^[a-zA-Z]:[\\/]' -or [IO.Path]::GetExtension($Executable) -ne '.exe') {
        throw 'Pass the absolute path to the trusted native Windows .exe.'
    }
    $file = Get-Item -LiteralPath $Executable -ErrorAction Stop
    if ($file -isnot [IO.FileInfo]) {
        throw 'The supplied scanner is not a file.'
    }
    $folder = Get-Item -LiteralPath $Workspace -ErrorAction Stop
    if ($folder -isnot [IO.DirectoryInfo]) {
        throw 'Workspace must be a directory.'
    }
    $startInfo = [Diagnostics.ProcessStartInfo]::new()
    $startInfo.FileName = $file.FullName
    $startInfo.WorkingDirectory = $file.DirectoryName
    $startInfo.UseShellExecute = $false
    $startInfo.CreateNoWindow = $true
    $startInfo.RedirectStandardOutput = $true
    $startInfo.RedirectStandardError = $true
    $startInfo.StandardOutputEncoding = [Text.Encoding]::UTF8
    foreach ($arg in @('scan', '--workspace', $folder.FullName, '--format', 'json')) {
        $startInfo.ArgumentList.Add($arg)
    }
    if ($EditorPython) {
        if (-not [IO.Path]::IsPathFullyQualified($EditorPython)) {
            throw 'EditorPython must be an absolute path.'
        }
        $startInfo.ArgumentList.Add('--editor-python')
        $startInfo.ArgumentList.Add($EditorPython)
    }
    if ($Redact) {
        $startInfo.ArgumentList.Add('--redact')
    }
    $process = [Diagnostics.Process]::Start($startInfo)
    try {
        $output = $process.StandardOutput.ReadToEndAsync()
        $errors = $process.StandardError.ReadToEndAsync()
        if (-not $process.WaitForExit($TimeoutSeconds * 1000)) {
            $process.Kill($true)
            throw 'Native scan timed out.'
        }
        if ($process.ExitCode -ne 0) {
            throw "Native scan exited with code $($process.ExitCode). Run the trusted scanner directly for details."
        }
        $json = $output.GetAwaiter().GetResult()
        [void]$errors.GetAwaiter().GetResult()
        return ConvertFrom-WsdReport -Json $json
    } finally {
        $process.Dispose()
    }
}

Export-ModuleMember -Function Invoke-WindowsSetupDoctor, Read-WindowsSetupDoctorReport
