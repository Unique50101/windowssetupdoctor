param([Parameter(Mandatory)][string] $Recipe, [Parameter(Mandatory)][string] $ScoopManifest)
$ErrorActionPreference = 'Stop'
$manifest = Get-Content -LiteralPath $ScoopManifest -Raw | ConvertFrom-Json -AsHashtable
$recipePath = (Resolve-Path -LiteralPath $Recipe).Path
$originalArchitecture = $env:PROCESSOR_ARCHITECTURE
$originalNativeArchitecture = $env:PROCESSOR_ARCHITEW6432
$script:fakeArchitectures = @()
function Get-CimInstance {
    param($ClassName, $Property)
    if ($ClassName -ne 'Win32_Processor' -or $Property -ne 'Architecture') {
        throw 'Expected a local Win32_Processor Architecture query.'
    }
    foreach ($architecture in $script:fakeArchitectures) {
        [pscustomobject]@{ Architecture = [uint16]$architecture }
    }
}
function Install-ChocolateyZipPackage {
    param($PackageName, $Url, $Checksum, $ChecksumType, $UnzipLocation)
    return @{
        name = $PackageName; url = $Url; hash = $Checksum
        hashType = $ChecksumType; location = $UnzipLocation
    }
}
function Assert-Recipe([string] $Asset) {
    $expected = $manifest.architecture[$Asset]
    $call = & $recipePath
    if ($call.name -ne 'windowssetupdoctor' -or $call.hashType -ne 'sha256' -or
        $call.url -ne $expected.url -or $call.hash -ne $expected.hash -or
        $call.location -ne (Split-Path -Parent $recipePath)) {
        throw "Incorrect Chocolatey install parameters for $Asset."
    }
}
function Assert-Rejected {
    try { $null = & $recipePath } catch { return }
    throw 'An unsupported or ambiguous native architecture was accepted.'
}
try {
    $env:PROCESSOR_ARCHITEW6432 = ''
    $env:PROCESSOR_ARCHITECTURE = 'AMD64'
    $script:fakeArchitectures = @(9, 9)
    Assert-Recipe '64bit'
    # Match Chocolatey on the ARM64 runner: the emulated process reports AMD64,
    # has no WOW64 override, and must still select the real ARM64 archive.
    $script:fakeArchitectures = @(12)
    Assert-Recipe 'arm64'
    $env:PROCESSOR_ARCHITECTURE = 'ARM64'
    Assert-Recipe 'arm64'
    $env:PROCESSOR_ARCHITECTURE = 'x86'
    $env:PROCESSOR_ARCHITEW6432 = 'ARM64'
    Assert-Recipe 'arm64'
    $script:fakeArchitectures = @(0)
    Assert-Rejected
    $script:fakeArchitectures = @()
    Assert-Rejected
    $script:fakeArchitectures = @(9, 12)
    Assert-Rejected
    Write-Host 'Chocolatey recipe native dispatch and checksums passed (installer and processor provider mocked).'
} finally {
    $env:PROCESSOR_ARCHITECTURE = $originalArchitecture
    $env:PROCESSOR_ARCHITEW6432 = $originalNativeArchitecture
}
