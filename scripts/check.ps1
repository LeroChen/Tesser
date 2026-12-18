#requires -Version 7.4
[CmdletBinding()]
param([switch]$WithAudio, [switch]$NativeWindows)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (!$IsWindows -or [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') {
    throw 'Tesser builds and tests on Windows x64.'
}
$old = @{}
foreach ($name in 'CGO_ENABLED', 'GOWORK', 'TESSER_TEST_HIDDEN_WINDOW', 'TESSER_REQUIRE_AUDIO') {
    $old[$name] = [Environment]::GetEnvironmentVariable($name)
}
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $env:CGO_ENABLED = '0'
    $env:GOWORK = 'off'
    $env:TESSER_TEST_HIDDEN_WINDOW = ''
    if ($WithAudio) {
        & ./scripts/prepare-audio.ps1
        $env:TESSER_REQUIRE_AUDIO = '1'
    }
    go mod download
    go mod verify
    go mod tidy -diff
    $needsFormat = gofmt -l .
    if ($needsFormat) { throw "Run gofmt on $needsFormat" }

    $before = Get-FileHash -Path 'tesser.png', 'devices/*.ico'
    go generate .
    $after = Get-FileHash -Path 'tesser.png', 'devices/*.ico'
    if (Compare-Object $before $after -Property Path, Hash) {
        throw 'Generated icons have changed. Review the output of go generate .'
    }

    go vet ./...
    go tool mygo vet .
    go test ./... -count=1 -timeout 3m
    if ($NativeWindows) {
        $env:TESSER_TEST_HIDDEN_WINDOW = '1'
        go test . -count=1 -v -timeout 45s
    }
    go tool mygo build -skip-installer
    $product = Get-Content -Raw ./mygo.json | ConvertFrom-Json
    $exe = Get-Item ./build/windows-amd64/Tesser.exe
    if ($exe.VersionInfo.ProductVersion -ne $product.version) {
        throw 'Windows product version differs from mygo.json.'
    }
    if ($WithAudio) {
        $runtime = 'build/windows-amd64/libfdk-aac-2.dll'
        $expected = (Get-FileHash 'resources/windows-amd64/libfdk-aac-2.dll').Hash
        if ((Get-FileHash $runtime).Hash -ne $expected -or !(Test-Path 'build/windows-amd64/FDK-AAC-NOTICE.txt')) {
            throw 'Invalid audio bundle.'
        }
    }
    Get-FileHash -LiteralPath $exe.FullName
} finally {
    Pop-Location
    foreach ($name in $old.Keys) {
        [Environment]::SetEnvironmentVariable($name, $old[$name])
    }
}
