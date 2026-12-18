<#
.SYNOPSIS
  Builds the single stockdash binary with the frontend embedded.

.DESCRIPTION
  1. Installs frontend dependencies if node_modules is missing (npm ci).
  2. Builds the frontend into backend/web/dist (npm run build).
  3. Builds the Go server, which embeds backend/web/dist.

  Works with Windows PowerShell 5.1 and PowerShell 7+.

.PARAMETER Test
  Run backend and frontend tests before building.

.PARAMETER Out
  Output path of the binary. Default: bin/stockdash(.exe).

.EXAMPLE
  .\build.ps1
  .\build.ps1 -Test
  .\build.ps1 -Out C:\tools\stockdash.exe
#>
param(
    [switch]$Test,
    [string]$Out
)

$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$frontend = Join-Path $root 'frontend'
$backend = Join-Path $root 'backend'

if (-not $Out) {
    $exe = ''
    if ($env:OS -eq 'Windows_NT') { $exe = '.exe' }
    $Out = Join-Path $root ('bin/stockdash' + $exe)
}
$Out = [System.IO.Path]::GetFullPath($Out)

function Invoke-Step {
    param([string]$Name, [string]$Dir, [scriptblock]$Command)
    Write-Host "==> $Name" -ForegroundColor Cyan
    Push-Location $Dir
    try {
        $global:LASTEXITCODE = 0
        & $Command
        if ($LASTEXITCODE -ne 0) { throw "$Name failed (exit code $LASTEXITCODE)" }
    }
    finally {
        Pop-Location
    }
}

foreach ($tool in 'go', 'npm') {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
        throw "$tool not found on PATH (need Go 1.25+ and Node.js 20.19+ / 22.12+)"
    }
}

if (-not (Test-Path (Join-Path $frontend 'node_modules'))) {
    Invoke-Step 'Install frontend dependencies' $frontend { npm ci --no-audit --no-fund }
}

if ($Test) {
    Invoke-Step 'Backend tests' $backend { go test ./... }
    Invoke-Step 'Frontend tests' $frontend { npm test }
}

Invoke-Step 'Build frontend' $frontend { npm run build }
Invoke-Step 'Build server' $backend { go build -trimpath -ldflags '-s -w' -o $Out ./cmd/server }

$size = [math]::Round((Get-Item $Out).Length / 1MB, 1)
Write-Host "==> Built $Out ($size MB)" -ForegroundColor Green
Write-Host "    Run it, then open http://127.0.0.1:8080"
