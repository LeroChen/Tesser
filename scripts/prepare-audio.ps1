#requires -Version 7.4
[CmdletBinding()]
param([string]$Archive)

$ErrorActionPreference = 'Stop'
$destination = Join-Path $PSScriptRoot '../resources/windows-amd64/libfdk-aac-2.dll'
$expectedDll = '7bfcf9e19e25d799b14369109eb8a9a8b891d35df57b68258bb52270fc743191'
$expectedPackage = 'e08846148086d898d4affa0303a3fcccd0dc97017487017e4cb18dab95a10150'
$url = 'https://repo.msys2.org/mingw/ucrt64/mingw-w64-ucrt-x86_64-fdk-aac-2.0.3-1-any.pkg.tar.zst'

function Assert-FileDigest([string]$Path, [string]$Expected) {
    if ((Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash -ne $Expected) {
        throw "SHA-256 mismatch for $Path. Check the source before retrying."
    }
}

if (Test-Path -LiteralPath $destination) {
    Assert-FileDigest $destination $expectedDll
    Write-Output 'Audio runtime verified.'
    return
}

$temp = [IO.Directory]::CreateTempSubdirectory('tesser-audio-')
try {
    if (!$Archive) {
        $Archive = Join-Path $temp.FullName 'fdk.pkg.tar.zst'
        Invoke-WebRequest -Uri $url -OutFile $Archive -MaximumRetryCount 2 -TimeoutSec 90
    }
    Assert-FileDigest $Archive $expectedPackage
    $member = 'ucrt64/bin/libfdk-aac-2.dll'
    & tar.exe -xf $Archive -C $temp.FullName $member
    if ($LASTEXITCODE) { throw 'Use a tar.exe with Zstandard support.' }
    $dll = Join-Path $temp.FullName $member
    Assert-FileDigest $dll $expectedDll
    [IO.File]::Copy($dll, $destination, $false)
    Write-Output 'Audio runtime installed and verified.'
} finally {
    # Remove only the scratch files created above, even on a failed check.
    foreach ($part in 'ucrt64/bin/libfdk-aac-2.dll', 'fdk.pkg.tar.zst') {
        [IO.File]::Delete((Join-Path $temp.FullName $part))
    }
    foreach ($part in 'ucrt64/bin', 'ucrt64') {
        $folder = Join-Path $temp.FullName $part
        if ([IO.Directory]::Exists($folder)) { [IO.Directory]::Delete($folder) }
    }
    $temp.Delete()
}
