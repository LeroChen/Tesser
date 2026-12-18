#requires -Version 7.4
[CmdletBinding()]
param([switch]$SkipInstaller)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $app = Get-Content ./mygo.json -Raw | ConvertFrom-Json
    if (!$app.updates.github -or !$app.updates.publicKey -or !$env:MYGO_UPDATER_PRIVATE_KEY) {
        throw 'Configure the public channel and supply MYGO_UPDATER_PRIVATE_KEY for the signing step.'
    }
    $flags = @('-platform', 'windows/amd64')
    if ($SkipInstaller) { $flags += '-skip-installer' }
    go tool mygo build @flags
    $dir = Join-Path $app.out 'windows-amd64'
    $file = Join-Path $dir 'update-windows-amd64.json'
    $manifest = Get-Content -LiteralPath $file -Raw | ConvertFrom-Json
    $name = "tesser-$($app.version)-windows-amd64.tar.gz"
    $expected = "https://github.com/$($app.updates.github)/releases/download/v$($app.version)/$name"
    $archive = Get-Item -LiteralPath (Join-Path $dir $name)
    if (!$manifest.signature2 -or $manifest.version -cne $app.version -or
        $manifest.url -cne $expected -or $manifest.size -ne $archive.Length) {
        throw 'Unexpected signed update metadata.'
    }
    $files = @($file, $archive.FullName)
    if (!$SkipInstaller) { $files += Join-Path $dir "tesser-setup-$($app.version)-amd64.exe" }
    Get-FileHash -Algorithm SHA256 -LiteralPath $files
} finally {
    Pop-Location
}
