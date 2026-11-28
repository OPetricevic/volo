<#
.SYNOPSIS
  Writes volo-api/models/intent.onnx.sha256 (the format `sha256sum -c` expects) and prints the
  command that publishes the model as a GitHub Release for the deploy workflow.

.DESCRIPTION
  intent.onnx is gitignored (64 MB). The deploy workflow downloads it from a GitHub Release
  and verifies this checksum before building the image. This script does NOT publish anything;
  it only creates the checksum file and shows you the exact `gh` command to run.

.EXAMPLE
  .\scripts\model-checksum.ps1
  .\scripts\model-checksum.ps1 -Tag model-v2
#>
param(
    # Pre-1.0 versioning: releases are 0.x and marked --prerelease until Volo is ready for 1.0.0.
    [string]$Tag = "model-0.1.0",
    [string]$ModelDir = (Join-Path (Split-Path $PSScriptRoot -Parent) "volo-api\models")
)

$ErrorActionPreference = "Stop"

$model = Join-Path $ModelDir "intent.onnx"
if (-not (Test-Path $model)) {
    throw "Model not found: $model`nTrain + export it first (volo-model/README.md), then copy volo-intent-quantized.onnx to volo-api/models/intent.onnx"
}

$hash = (Get-FileHash -Algorithm SHA256 $model).Hash.ToLower()
$sumFile = Join-Path $ModelDir "intent.onnx.sha256"
# sha256sum format: "<hash><two spaces><filename>", LF line ending, no BOM
[System.IO.File]::WriteAllText($sumFile, "$hash  intent.onnx`n", (New-Object System.Text.UTF8Encoding($false)))

$sizeMb = [math]::Round((Get-Item $model).Length / 1MB, 1)
Write-Host "Model:    $model ($sizeMb MB)"
Write-Host "SHA-256:  $hash"
Write-Host "Wrote:    $sumFile"
Write-Host ""
Write-Host "To publish it for CI (run this yourself; it uploads to GitHub):"
Write-Host "  gh release create $Tag `"$model`" `"$sumFile`" --prerelease --title `"Intent model $Tag`" --notes `"DistilBERT intent classifier (int8 ONNX). SHA-256 $hash`""
Write-Host ""
Write-Host "The deploy workflow downloads release '$Tag' by default (override with the MODEL_RELEASE_TAG repo variable)."
