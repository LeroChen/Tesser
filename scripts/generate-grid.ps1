# Regenerate the test-only full-range 4:4:4 grid with FFmpeg and libx265.
[CmdletBinding()]
param([string]$Encoder = 'ffmpeg')
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    & $Encoder -v error -nostdin -f lavfi -i "nullsrc=s=1920x1080:r=1,format=yuv444p,geq=lum='62+15*floor(X/240)+4*floor(Y/135)':cb='86+12*floor(Y/135)':cr='100+8*floor(X/240)'" `
        -frames:v 1 -pix_fmt yuv444p -c:v libx265 -preset ultrafast -tune zerolatency `
        -x265-params "lossless=1:min-cu-size=16:range=full:colorprim=bt709:transfer=bt709:colormatrix=bt709:info=0:log-level=error:pools=2" `
        -f hevc -y internal/mf/testdata/grid444.h265
    if ($LASTEXITCODE) { throw 'Failed to generate the decoder grid.' }
} finally {
    Pop-Location
}
