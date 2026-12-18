#requires -Version 7.4
[CmdletBinding()]
param([switch]$SmokeTest, [switch]$LocalKey, [string]$NsisArchive)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path $PSScriptRoot
$oldPath = $env:PATH
$oldConfig = $env:NSISCONFDIR
$oldKey = $env:MYGO_UPDATER_PRIVATE_KEY
$env:MYGO_UPDATER_PRIVATE_KEY = $null
$work = Join-Path $root ('dist/work-' + [guid]::NewGuid().ToString('N'))
Push-Location $root
try {
    if ($SmokeTest -and $LocalKey) { throw 'Installer tests never use release keys.' }
    if (git status --porcelain --untracked-files=no) { throw 'Commit tracked changes before packaging.' }
    $revision = git rev-parse HEAD
    $app = Get-Content mygo.json -Raw | ConvertFrom-Json -AsHashtable
    $version = $app.version
    if ($version -notmatch '^\d+\.\d+\.\d+$' -or $app.updates.github -cne 'LeroChen/Tesser' -or
        !$app.updates.publicKey) { throw 'Unexpected version or update channel.' }
    $src = New-Item -Type Directory -Path "$work/source"
    $sourceZip = "$work/Tesser-$version-source.zip"
    git archive --format=zip -o $sourceZip $revision
    Expand-Archive -LiteralPath $sourceZip -DestinationPath $src.FullName

    # Use an isolated NSIS config. MyGo uses the finish page's readme
    # checkbox for "Create a desktop shortcut". Make it opt-in.
    if (!$NsisArchive) {
        $NsisArchive = "$work/nsis.zip"
        Invoke-WebRequest 'https://github.com/egoist/mygo/releases/download/nsis-3.13/nsis-3.13.zip' -OutFile $NsisArchive -MaximumRetryCount 2 -TimeoutSec 90
    }
    if ((Get-FileHash -LiteralPath $NsisArchive).Hash -ne 'ba63dffc4410ee89193e1cb5a41989991bd77c61068da17e3156d136b7b0b3d8') {
        throw 'NSIS archive digest mismatch.'
    }
    Expand-Archive -LiteralPath $NsisArchive -DestinationPath $work
    $env:NSISCONFDIR = "$work/nsis-3.13"
    $env:PATH = "$work\nsis-3.13\Bin;$oldPath"
    Set-Content "$work/nsis-3.13/nsisconf.nsh" '!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED' -Encoding ascii
    Set-Location $src.FullName
    $notices = New-Item -ItemType Directory -Path 'resources/windows-amd64/Licenses'
    Copy-Item README.third-party.md $notices.FullName
    Copy-Item LICENSE "$notices/GPL-2.0.txt"
    Copy-Item icons/LICENSE "$notices/icons.txt"
    Copy-Item LICENSES/*.txt $notices.FullName
    if ($SmokeTest) {
        $suffix = [guid]::NewGuid().ToString('N')
        $app.identifier = "local.tesser.test.$suffix"
        $app.windows.displayName = "Tesser Test $suffix"
        $app.windows.installDirName = $app.windows.displayName
        $app | ConvertTo-Json -Depth 20 | Set-Content mygo.json -Encoding utf8NoBOM
    } elseif ($LocalKey) {
        $file = Join-Path $env:LOCALAPPDATA 'TesserRelease/update.dpapi'
        $key = [Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($file), $null, 'CurrentUser')
        try { $env:MYGO_UPDATER_PRIVATE_KEY = [Convert]::ToBase64String($key) }
        finally { [Array]::Clear($key) }
    } elseif ($oldKey) {
        $env:MYGO_UPDATER_PRIVATE_KEY = $oldKey
    } else { throw 'Supply an update signing key or use -SmokeTest.' }

    try { go tool mygo build -platform windows/amd64 }
    finally { $env:MYGO_UPDATER_PRIVATE_KEY = $null }
    $bin = (Resolve-Path build/windows-amd64).Path
    $setup = Get-Item "$bin/tesser-setup-$version-amd64.exe"
    if ((Get-Item "$bin/Tesser.exe").VersionInfo.ProductVersion -ne $version -or
        (Test-Path "$bin/libfdk-aac-2.dll")) { throw 'Unexpected payload.' }
    if ($SmokeTest) {
        & ./scripts/test-installer.ps1 -Setup $setup.FullName -Suffix $suffix -Version $version
        return
    }
    $manifest = "$bin/update-windows-amd64.json"
    $archive = "$bin/tesser-$version-windows-amd64.tar.gz"
    go run ./scripts/verifyupdate $manifest $archive
    $out = New-Item -ItemType Directory -Path "$root/dist/$version-$revision"
    Copy-Item $setup.FullName "$out/Tesser-Setup-$version-x64.exe"
    Copy-Item $manifest,$archive,$sourceZip $out.FullName
    $hashes = foreach ($file in (Get-ChildItem $out.FullName -File | Sort-Object Name)) {
        (Get-FileHash $file.FullName).Hash.ToLowerInvariant() + '  ' + $file.Name
    }
    $hashes | Set-Content "$out/SHA256SUMS.txt" -Encoding ascii
    Write-Output $out.FullName
    $hashes
} finally {
    Pop-Location
    $env:MYGO_UPDATER_PRIVATE_KEY = $oldKey
    $env:PATH = $oldPath
    $env:NSISCONFDIR = $oldConfig
    if ((Test-Path -LiteralPath $work) -and
        (Split-Path (Resolve-Path -LiteralPath $work).Path) -eq (Join-Path $root 'dist') -and
        (Split-Path $work -Leaf) -match '^work-[a-f0-9]{32}$') {
        Remove-Item -LiteralPath $work -Force -Recurse
    }
}
