# Builds GIOS.exe from source. Needs Go 1.26 and Node.js 24.
#
#   scripts\build.ps1          build
#   scripts\build.ps1 -Test    run every test first

param([switch]$Test)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot

function Step([string]$what, [scriptblock]$run) {
    Write-Host $what
    & $run
    if ($LASTEXITCODE -ne 0) { throw "$what failed." }
}

Push-Location (Join-Path $root 'web')
try {
    if (-not (Test-Path node_modules)) { Step 'Fetching web libraries' { npm ci --no-audit --no-fund } }
    if ($Test) {
        Step 'Checking the interface' { npx tsc --noEmit }
        Step 'Testing the interface' { npx vitest run }
    }
    Step 'Building the interface' { npx vite build }
} finally { Pop-Location }

Push-Location $root
try {
    if ($Test) { Step 'Testing the program' { go test ./... } }
    Step 'Building GIOS.exe' { go build -trimpath -ldflags '-s -w -H=windowsgui' -o GIOS.exe ./cmd/gios }
} finally { Pop-Location }
Write-Host "Done: $(Join-Path $root 'GIOS.exe')"
