#requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Setup,
    [Parameter(Mandatory)][ValidatePattern('^[a-f0-9]{32}$')][string]$Suffix,
    [Parameter(Mandatory)][string]$Version
)
$ErrorActionPreference = 'Stop'
$name = "Tesser Test $Suffix"
$dir = Join-Path $env:LOCALAPPDATA "Programs/$name"
$key = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\local.tesser.test.$Suffix"
$start = Join-Path ([Environment]::GetFolderPath('Programs')) "$name.lnk"
$desktop = Join-Path ([Environment]::GetFolderPath('Desktop')) "$name.lnk"
foreach ($path in $dir,$key,$start,$desktop) {
    if (Test-Path -LiteralPath $path) { throw 'Test installation already exists.' }
}
function Invoke-SilentSetup([string]$File) {
    $proc = Start-Process -FilePath $File -ArgumentList '/S' -WindowStyle Hidden -Wait -PassThru
    if ($proc.ExitCode) { throw "Installer exited with $($proc.ExitCode)." }
}
try {
    foreach ($phase in 'Install','Reinstall') {
        Invoke-SilentSetup $Setup
        $entry = Get-ItemProperty -LiteralPath $key
        if ($entry.InstallLocation.TrimEnd('\') -ne $dir -or $entry.DisplayVersion -ne $Version -or
            !(Test-Path $start) -or (Test-Path $desktop) -or !(Test-Path "$dir/Licenses/GPL-3.0.txt") -or
            (Get-FileHash "$dir/Tesser.exe").Hash -ne (Get-FileHash 'build/windows-amd64/Tesser.exe').Hash -or
            (Get-FileHash "$dir/libfdk-aac-2.dll").Hash -ne '7bfcf9e19e25d799b14369109eb8a9a8b891d35df57b68258bb52270fc743191') {
            throw "$phase failed verification."
        }
        Write-Output "$phase verified."
    }
} finally {
    if ((Test-Path $key) -and (Get-ItemProperty -LiteralPath $key).InstallLocation.TrimEnd('\') -eq $dir -and
        (Test-Path -LiteralPath "$dir/Uninstall.exe")) {
        Invoke-SilentSetup "$dir/Uninstall.exe"
    }
}
foreach ($path in $dir,$key,$start,$desktop) {
    if (Test-Path -LiteralPath $path) { throw "Remaining installer artifact $path" }
}
Write-Output 'Uninstall verified.'
