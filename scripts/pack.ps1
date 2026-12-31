# Packs a finished GIOS.exe for a release into bin\release: a zip, its checksum
# and the notes, taken from CHANGELOG.md. The release workflow runs this.
#
#   scripts\pack.ps1 -Tag v1.0.0

param([Parameter(Mandatory)][string]$Tag)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$read = { param($name) [IO.File]::ReadAllText((Join-Path $root $name)) }

$version = [regex]::Match((& $read 'internal\api\more.go'), 'Version = "([\d.]+)"').Groups[1].Value
if ($Tag -ne "v$version") { throw "The tag is $Tag, but the program says $version. Change internal\api\more.go or the tag." }
$notes = [regex]::Match((& $read 'CHANGELOG.md'), "(?ms)^## $([regex]::Escape($version))\b[^\n]*\n(.*?)(?=^## |\z)").Groups[1].Value.Trim()
if (-not $notes) { throw "CHANGELOG.md has no section for $version." }

$out = Join-Path $root 'bin\release'
$name = "GIOS-$version-windows-x64"
$dir = Join-Path $out $name
if (Test-Path $out) { Remove-Item $out -Recurse -Force }
New-Item -ItemType Directory (Join-Path $dir 'scripts') | Out-Null
Copy-Item (Join-Path $root 'GIOS.exe'), (Join-Path $root 'LICENSE'), (Join-Path $root 'THIRD-PARTY-NOTICES.txt') $dir
Copy-Item (Join-Path $root 'scripts\get-model.ps1') (Join-Path $dir 'scripts')

$zip = Join-Path $out "$name.zip"
Compress-Archive $dir $zip
Remove-Item $dir -Recurse -Force
$sum = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower()
$plain = New-Object Text.UTF8Encoding $false
[IO.File]::WriteAllText((Join-Path $out 'SHA256SUMS.txt'), "$sum  $name.zip`n", $plain)

$start = @"
**To start:** download ``$name.zip``, unpack the folder and double-click ``GIOS.exe``. It needs Windows 10 or 11 with Microsoft Edge or Google Chrome.

**For personal, non-commercial use only.** Several sources of the data, among them Open-Meteo, OpenSky, adsb.fi and CoinGecko, allow their free service only on that condition. The README tells more.

Windows will warn about an unknown publisher, because the program is not signed. This file was built from the source code of this tag by GitHub, and its SHA-256 is ``$sum``.
"@
[IO.File]::WriteAllText((Join-Path $out 'notes.md'), "$notes`n`n$start`n", $plain)
Write-Host "Packed $zip"
