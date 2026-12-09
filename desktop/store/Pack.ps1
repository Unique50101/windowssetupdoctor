# Build a Store staging directory or an unsigned MSIX. This never uploads a file.
[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidatePattern('^[A-Za-z0-9][A-Za-z0-9.\-]{2,49}$')]
    [string] $IdentityName,

    [Parameter(Mandatory)]
    [ValidatePattern('^CN=\S.*$')]
    [string] $Publisher,

    [Parameter(Mandatory)]
    [ValidateLength(1, 256)]
    [string] $PublisherDisplayName,

    [Version] $Version = '1.0.0.0',
    [ValidateSet('x64', 'arm64')]
    [string] $Architecture = 'x64',
    [string] $OutDirectory = (Join-Path $PSScriptRoot '..' 'build'),
    [string] $Go = 'go',
    [string] $MakeAppx = 'MakeAppx.exe',
    [switch] $PrepareOnly
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if ($IdentityName -like 'PartnerCenter*' -or $Publisher -like 'CN=PartnerCenter*' -or $PublisherDisplayName -like 'PartnerCenter*') {
    throw 'Use the actual Product identity values from Partner Center, not placeholders.'
}
if ($Version.Build -lt 0 -or $Version.Revision -ne 0 -or $Version.Major -gt 65535 -or $Version.Minor -gt 65535 -or $Version.Build -gt 65535) {
    throw 'Use a four-part MSIX version with revision 0, such as 1.0.0.0.'
}
if (-not $PrepareOnly -and [Environment]::OSVersion.Platform -ne 'Win32NT') {
    throw 'Use -PrepareOnly when building outside Windows. MakeAppx is a Windows SDK tool.'
}

$repo = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..' '..')).ProviderPath
$dest = New-Item -Path $OutDirectory -ItemType Directory -Force
$stage = New-Item -Path (Join-Path $dest.FullName "Staging.$Architecture.$([guid]::NewGuid().ToString('N'))") -ItemType Directory
$assets = New-Item -Path (Join-Path $stage.FullName 'Assets') -ItemType Directory
Get-ChildItem (Join-Path $PSScriptRoot 'assets') -Filter '*.png' | Copy-Item -Destination $assets.FullName

[xml] $manifest = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'AppxManifest.xml')
$identity = $manifest.Package.Identity
$identity.SetAttribute('Name', $IdentityName)
$identity.SetAttribute('Publisher', $Publisher)
$identity.SetAttribute('ProcessorArchitecture', $Architecture)
$identity.SetAttribute('Version', $Version.ToString())
$manifest.Package.Properties.PublisherDisplayName = $PublisherDisplayName
$manifest.Save((Join-Path $stage.FullName 'AppxManifest.xml'))

$previousOS, $previousArch, $previousCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location -LiteralPath $repo
try {
    $env:GOOS = 'windows'
    $env:GOARCH = if ($Architecture -eq 'x64') { 'amd64' } else { 'arm64' }
    $env:CGO_ENABLED = '0'
    $gui = Join-Path $stage.FullName 'WindowsSetupDoctorApp.exe'
    $native = Join-Path $stage.FullName 'windowssetupdoctor.exe'
    $productVersion = "$($Version.Major).$($Version.Minor).$($Version.Build)"
    & $Go build -trimpath -buildvcs=false -ldflags '-H=windowsgui -s -w' -o $gui './desktop'
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the desktop app.' }
    & $Go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$productVersion" -o $native './cmd/windows-setup-doctor'
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the diagnostic engine.' }
    Copy-Item -LiteralPath 'LICENSE' -Destination (Join-Path $stage.FullName 'LICENSE.txt')
} finally {
    Pop-Location
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $previousOS, $previousArch, $previousCGO
}

if ($PrepareOnly) {
    Write-Output $stage.FullName
    return
}
$package = Join-Path $dest.FullName "WindowsSetupDoctor.$Version.$Architecture.msix"
if (Test-Path -LiteralPath $package) { throw "Package already exists: $package" }
& $MakeAppx pack /d $stage.FullName /p $package /h SHA256 /no
if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $package -PathType Leaf)) { throw 'MakeAppx could not create the MSIX package.' }
Get-FileHash -LiteralPath $package -Algorithm SHA256
