#requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidatePattern('^[a-zA-Z0-9-]+/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$')][string]$Repository,
    [Parameter(Mandatory)][string]$PublicKeyFile
)

$ErrorActionPreference = 'Stop'
$path = Join-Path $PSScriptRoot '../mygo.json'
$config = Get-Content -LiteralPath $path -Raw | ConvertFrom-Json -AsHashtable
$publicKey = (Get-Content -LiteralPath $PublicKeyFile -Raw).Trim()
if ($publicKey -cnotmatch '^[a-zA-Z0-9+/]{43}=$' -or [Convert]::FromBase64String($publicKey).Length -ne 32) {
    throw 'Use the public .pub file emitted by mygo keygen.'
}
if ($config.updates -and ($config.updates.publicKey -cne $publicKey -or $config.updates.github -ne $Repository)) {
    throw 'An update channel already exists. Plan a migration before changing its key or repository.'
}
$config.updates = [ordered]@{
    github = $Repository
    publicKey = $publicKey
    tagPrefix = 'v'
    deltas = 0
}
$json = ($config | ConvertTo-Json -Depth 32).Replace("`r`n", "`n")
[IO.File]::WriteAllText($path, $json + "`n")
Write-Output "Review mygo.json before building the first signed release for $Repository."
