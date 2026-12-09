param([Parameter(Mandatory)][string] $Recipe, [Parameter(Mandatory)][string] $ScoopManifest)
$ErrorActionPreference = 'Stop'
$manifest = Get-Content -LiteralPath $ScoopManifest -Raw | ConvertFrom-Json -AsHashtable
$recipePath = (Resolve-Path -LiteralPath $Recipe).Path
$originalArchitecture = $env:PROCESSOR_ARCHITECTURE
$originalNativeArchitecture = $env:PROCESSOR_ARCHITEW6432
function Install-ChocolateyZipPackage {
    param($PackageName, $Url, $Checksum, $ChecksumType, $UnzipLocation)
    return @{
        name = $PackageName; url = $Url; hash = $Checksum
        hashType = $ChecksumType; location = $UnzipLocation
    }
}
try {
    $env:PROCESSOR_ARCHITEW6432 = ''
    foreach ($pair in @(@('AMD64', '64bit'), @('ARM64', 'arm64'))) {
        $env:PROCESSOR_ARCHITECTURE = $pair[0]
        $expected = $manifest.architecture[$pair[1]]
        $call = & $recipePath
        if ($call.name -ne 'windowssetupdoctor' -or $call.hashType -ne 'sha256' -or
            $call.url -ne $expected.url -or $call.hash -ne $expected.hash -or
            $call.location -ne (Split-Path -Parent $recipePath)) {
            throw "Incorrect Chocolatey install parameters for $($pair[0])."
        }
    }
    $env:PROCESSOR_ARCHITECTURE = 'x86'
    $env:PROCESSOR_ARCHITEW6432 = 'ARM64'
    $nativeCall = & $recipePath
    if ($nativeCall.url -ne $manifest.architecture.arm64.url) {
        throw 'Emulated process did not use the ARM64 ZIP.'
    }
    $env:PROCESSOR_ARCHITEW6432 = ''
    $rejected = $false
    try { $null = & $recipePath } catch { $rejected = $true }
    if (-not $rejected) { throw 'Unsupported x86 Windows was accepted.' }
    Write-Host 'Chocolatey recipe dispatch and checksums passed (installer mocked).'
} finally {
    $env:PROCESSOR_ARCHITECTURE = $originalArchitecture
    $env:PROCESSOR_ARCHITEW6432 = $originalNativeArchitecture
}
