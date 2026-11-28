<#
.SYNOPSIS
  Generates VOLO_JWT_SECRET and VOLO_REDIS_PASSWORD and writes them into .env.

.DESCRIPTION
  - Creates .env from .env.example if it does not exist.
  - Only fills values that are currently EMPTY, so re-running never rotates a
    secret that is already in use. Pass -Force to rotate them.
  - Uses a cryptographic RNG (no openssl needed).

.EXAMPLE
  .\scripts\gen-secrets.ps1
  .\scripts\gen-secrets.ps1 -Force
#>
param(
    [string]$EnvFile = (Join-Path (Split-Path $PSScriptRoot -Parent) ".env"),
    [switch]$Force
)

$ErrorActionPreference = "Stop"

function New-HexSecret([int]$Bytes) {
    $buf = New-Object byte[] $Bytes
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($buf) } finally { $rng.Dispose() }
    -join ($buf | ForEach-Object { $_.ToString("x2") })
}

$example = Join-Path (Split-Path $EnvFile -Parent) ".env.example"
if (-not (Test-Path $EnvFile)) {
    if (-not (Test-Path $example)) { throw ".env.example not found next to $EnvFile" }
    Copy-Item $example $EnvFile
    Write-Host "Created $EnvFile from .env.example"
}

$lines = Get-Content $EnvFile
$secrets = [ordered]@{
    VOLO_JWT_SECRET     = { New-HexSecret 32 }   # 64 hex chars
    VOLO_REDIS_PASSWORD = { New-HexSecret 16 }   # 32 hex chars
}

foreach ($key in $secrets.Keys) {
    $idx = [array]::FindIndex($lines, [Predicate[string]] { param($l) $l -match "^\s*$key\s*=" })
    $current = if ($idx -ge 0) { ($lines[$idx] -replace "^\s*$key\s*=", "" -replace "\s+#.*$", "").Trim() } else { "" }

    if ($current -and -not $Force) {
        Write-Host "  $key already set - kept (use -Force to rotate)"
        continue
    }

    $value = & $secrets[$key]
    $line = "$key=$value"
    if ($idx -ge 0) { $lines[$idx] = $line } else { $lines += $line }
    Write-Host "  $key generated"
}

Set-Content -Path $EnvFile -Value $lines -Encoding utf8
Write-Host "Done. Values written to $EnvFile (not printed; the file is gitignored)."
