$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (-not $env:OPENCODE_API_KEY) { $env:OPENCODE_API_KEY = [Environment]::GetEnvironmentVariable("OPENCODE_API_KEY","User") }
docker compose up -d --build --wait
if ($LASTEXITCODE) { throw "Docker startup failed" }
Write-Host "http://127.0.0.1:8090"
