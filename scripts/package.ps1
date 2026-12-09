# Run on a Windows machine with Go, Node and npm. No publishing takes place.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Set-Location (Resolve-Path (Join-Path $PSScriptRoot '..'))
$root = (Get-Location).Path
$version = (Get-Content extension/package.json -Raw | ConvertFrom-Json).version
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'Invalid release version.' }

function Run([string]$Program, [string[]]$Arguments) {
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program failed with exit $LASTEXITCODE." }
}

$dest = New-Item -ItemType Directory -Path (Join-Path $root 'dist/release') -Force
$targets = @(
    @{ go = 'amd64'; arch = 'x64' },
    @{ go = 'arm64'; arch = 'arm64' }
)
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
foreach ($target in $targets) {
    $arch = $target.arch
    $env:GOARCH = $target.go
    $standalone = New-Item -ItemType Directory -Path "dist/staging/$arch/standalone" -Force
    $stage = New-Item -ItemType Directory -Path "dist/staging/$arch/extension" -Force
    $bin = Join-Path $standalone.FullName 'windowssetupdoctor.exe'
    Run go @('build', '-trimpath', '-buildvcs=false', '-ldflags', "-s -w -X main.version=$version", '-o', $bin, './cmd/windows-setup-doctor')
    $gui = Join-Path $standalone.FullName 'WindowsSetupDoctorApp.exe'
    Run go @('build', '-trimpath', '-buildvcs=false', '-ldflags', '-H=windowsgui -s -w', '-o', $gui, './desktop')
    Copy-Item LICENSE,README.md $standalone.FullName
    Compress-Archive -Path "$($standalone.FullName)/*" -DestinationPath (Join-Path $dest.FullName "windowssetupdoctor.windows.$arch.zip") -Force
    foreach ($name in @('extension.js','report.js','README.md','CHANGELOG.md','LICENSE','package.json','.vscodeignore','media')) {
        Copy-Item -Recurse -Force (Join-Path 'extension' $name) $stage.FullName
    }
    $stageBin = New-Item -ItemType Directory -Path (Join-Path $stage.FullName 'bin') -Force
    Copy-Item $bin $stageBin.FullName
    Push-Location $stage.FullName
    try {
        Run npx @('--yes', '@vscode/vsce@4.1.1', 'package', '--target', "win32-$arch", '--no-dependencies', '--out', (Join-Path $dest.FullName "windowssetupdoctor.win32.$arch.vsix"))
    } finally {
        Pop-Location
    }

    if ($arch -eq 'x64' -and [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq 'X64') {
        # Run the *packaged* executable on Windows, not just the build output.
        $unpacked = New-Item -ItemType Directory -Path 'dist/smoketest' -Force
        Expand-Archive -Path (Join-Path $dest.FullName "windowssetupdoctor.windows.$arch.zip") -DestinationPath $unpacked.FullName -Force
        if (-not (Test-Path (Join-Path $unpacked.FullName 'WindowsSetupDoctorApp.exe') -PathType Leaf)) { throw 'Missing desktop binary.' }
        $shipped = Join-Path $unpacked.FullName 'windowssetupdoctor.exe'
        $printed = & $shipped --version
        if ($LASTEXITCODE -or "$printed" -notmatch [regex]::Escape($version)) { throw 'Version check failed.' }
        $reportOutput = & $shipped scan --workspace "$root" --format json --redact
        if ($LASTEXITCODE) { throw 'Scan failed.' }
        $report = ($reportOutput -join "`n") | ConvertFrom-Json
        if ($report.schemaVersion -ne 1 -or $report.platform -ne 'windows') { throw 'Unexpected Windows JSON report.' }
        Write-Host 'Packaged executable version and Windows JSON scan passed.'
    }
}

Get-ChildItem $dest.FullName -File | Where-Object Name -ne 'SHA256SUMS.txt' | Sort-Object Name | ForEach-Object {
    "{0}  {1}" -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant(), $_.Name
} | Set-Content -Path (Join-Path $dest.FullName 'SHA256SUMS.txt') -Encoding ascii
