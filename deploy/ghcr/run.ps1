# Deploy OpenKnowledge from GHCR with docker run.
# Usage: .\run.ps1 [v1.0.2|latest]
param(
  [string]$Tag = "v1.0.2",
  [string]$Registry = "jjq19920608"  # or ghcr.io/jjq1019351137
)

$ErrorActionPreference = "Stop"
$Image = "${Registry}/openknowledge:$Tag"
$Name = "openknowledge"
$Root = $PSScriptRoot
$DataDir = Join-Path $Root "data"

New-Item -ItemType Directory -Force -Path $DataDir | Out-Null

Write-Host "==> Pull $Image"
docker pull $Image
if ($LASTEXITCODE -ne 0) { throw "docker pull failed" }

$exists = docker ps -a --format "{{.Names}}" | Where-Object { $_ -eq $Name }
if ($exists) {
  Write-Host "==> Remove existing container $Name"
  docker rm -f $Name | Out-Null
}

Write-Host "==> Run $Name"
docker run -d `
  --name $Name `
  --restart unless-stopped `
  -p 8080:8080 `
  -e OK_HOST=0.0.0.0 `
  -e OK_PORT=8080 `
  -e OK_DATA_DIR=/data `
  -e OK_STATIC_DIR=/app/web `
  -e OK_BUSY_TIMEOUT_MS=5000 `
  -e OK_BACKUP_RETAIN=10 `
  -v "${DataDir}:/data" `
  $Image
if ($LASTEXITCODE -ne 0) { throw "docker run failed" }

Start-Sleep -Seconds 2
Write-Host "==> Health"
try {
  Invoke-RestMethod "http://127.0.0.1:8080/api/v1/health" | ConvertTo-Json -Compress
} catch {
  Write-Host "(health not ready yet; check: docker logs $Name)"
}

Write-Host ""
Write-Host "Create API key:"
Write-Host "  docker exec -it $Name openknowledge key create --device docker --platform linux"
Write-Host "Open: http://127.0.0.1:8080/"
Write-Host "Data: $DataDir"
