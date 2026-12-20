param([switch]$Browser)
$ErrorActionPreference='Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
if ($Browser) {
    if (-not $env:OPENCODE_API_KEY) { $env:OPENCODE_API_KEY=[Environment]::GetEnvironmentVariable('OPENCODE_API_KEY','User') }
    if (-not $env:OPENCODE_API_KEY) {throw 'OpenCode Go key required for browser run'}
    if (-not (Test-Path .cache/node_modules/playwright-core)) {
        npm.cmd install --no-save --no-package-lock --no-audit --no-fund --prefix .cache playwright-core
        if ($LASTEXITCODE) {throw 'Playwright unavailable'}
    }
}
docker compose -f compose.lab.yaml up -d --wait
if ($LASTEXITCODE) {throw 'Lab unavailable'}
function Invoke-LabCase($Case,$Report){
    go test -tags lab -count=1 -v -run $Case ./internal/app 2>&1 | Tee-Object "docs/reports/$Report.txt"
    if ($LASTEXITCODE) {throw "Lab failed: $Case"}
}
$previous=$env:FLASHBUY_BROWSER
try {
    Invoke-LabCase '^(TestLab|TestZenProtocol)$' 'latest'
    Invoke-LabCase '^TestSustained$' 'latest-steady'
    if ($Browser) {
        $env:FLASHBUY_BROWSER='1'
        Invoke-LabCase '^TestBrowser$' 'latest-browser'
    }
} finally {
    $env:FLASHBUY_BROWSER=$previous
    docker compose -f compose.lab.yaml stop
}
