#requires -Version 7.4
# Inspect the Git index, including files added with git add -f.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $entries = @(git -c core.quotepath=false ls-files --stage)
    if (!$entries.Count) { throw 'No tracked files. Stage the intended source tree first.' }
    $bad = [System.Collections.Generic.List[string]]::new()
    $tracked = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    foreach ($entry in $entries) {
        if ($entry -notmatch '^100(644|755) [a-f0-9]+ 0\t([^\t"]+)$') {
            throw 'Only regular files with safe paths may be packaged.'
        }
        $path = $Matches[2]
        [void]$tracked.Add($path)
        if ($path -match '(^|/)(build|dist|vendor|analysis|captures|profiles|\.codex|\.agents|\.idea|\.vscode|\.env[^/]*)(/|$)' -or
            $path -match '(^|/)(config\.json|AGENTS\.md|tesser-native\.png)$' -or
            $path -match '\.(exe|dll|pdb|syso|msi|lnk|zip|bak|log|prof|key|p12|pfx|pem|dmp|pcap\w*|etl)$') {
            $bad.Add($path)
        }
    }
    # Print file names only. Protocol tests contain public known-answer vectors.
    $rules = @(
        '-----BEGIN ([A-Z0-9 ]+ )?PRIVATE KEY-----',
        '(gh[pousr]_[[:alnum:]]{32,}|github_pat_[[:alnum:]_]{50,}|AKIA[A-Z0-9]{16}|sk-[[:alnum:]_-]{32,})',
        '(^|[^[:alnum:]])[A-Za-z]:[\\/]+Users[\\/]+[[:alnum:]_.-]+[\\/]'
    )
    foreach ($rule in $rules) {
        $PSNativeCommandUseErrorActionPreference = $false
        $hits = @(git grep --cached -IlE -e $rule -- .)
        if ($LASTEXITCODE -gt 1) { throw 'git grep failed.' }
        $PSNativeCommandUseErrorActionPreference = $true
        foreach ($hit in $hits) { $bad.Add($hit) }
    }
    if ($bad.Count) { throw "Review staged files before publication: $($bad -join ', ')" }
    # Validate the exact staged text and case, including on Windows.
    $manifest = git show ':mygo.json' | ConvertFrom-Json
    $version = $manifest.version
    $releases = @(git show ':CHANGELOG.md' | Where-Object { $_ -match '^## ' })
    if ($version -notmatch '^\d+\.\d+\.\d+$' -or $releases[0] -cne "## $version") {
        throw 'The first release in CHANGELOG.md must match mygo.json.'
    }
    $root = (Get-Location).Path
    $links = 0
    foreach ($file in $tracked) {
        if ($file -notlike '*.md') { continue }
        $body = (git show ":$file") -join "`n"
        if ($file -cin 'README.md','README.en.md' -and !$body.Contains("badge/version-$version-")) {
            throw "Check the version badge in $file."
        }
        if ($file -cin 'README.md','README.en.md' -and !$body.Contains('](https://github.com/LeroChen/Tesser/releases/latest)')) {
            throw "Check the latest release link in $file."
        }
        $dir = [IO.Path]::GetDirectoryName((Join-Path $root $file))
        foreach ($link in [regex]::Matches($body, '(?:\]\(|(?:srcset|src|href)=")([^\s")#]+)')) {
            $target = $link.Groups[1].Value
            if ($target -match '^https?://') { continue }
            $full = [IO.Path]::GetFullPath($target, $dir)
            $relative = [IO.Path]::GetRelativePath($root, $full).Replace('\','/').TrimEnd('/')
            if (!$tracked.Contains($relative) -and !$tracked.Where({ $_.StartsWith("$relative/", [StringComparison]::Ordinal) }, 'First').Count) {
                throw "Missing staged link in $file -> $target"
            }
            $links++
        }
    }
    Write-Output "Checked $($entries.Count) tracked files, $links local links and release $version."
} finally {
    Pop-Location
}
