param([ValidateRange(15,3600)][int]$Delay=120,[switch]$Fast,[switch]$SkipStart)
$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
if (!$SkipStart) {
    if ($Fast) { $env:FLASHBUY_DEMO_FAST='1' }
    & ./start.ps1
}
$base='http://127.0.0.1:8090'
$tag=[guid]::NewGuid().ToString('N').Substring(0,8)
$password=[guid]::NewGuid().ToString('N').Substring(0,14)
$admin="host$tag"
$buyer="guest$tag"
function Register-DemoUser($name) {
    Invoke-RestMethod "$base/register" -Method Post -Body @{name=$name;password=$password}
}
$hostAccount=Register-DemoUser $admin
$null=Register-DemoUser $buyer
& ./scripts/grant-admin.ps1 -UserId $hostAccount.user.ID
$login=Invoke-RestMethod "$base/login" -Method Post -Body @{name=$admin;password=$password}
if (!$login.user.Admin) { throw 'Demo admin not granted' }
$headers=@{Authorization="Bearer $($login.token)"}
function Publish-DemoSale($sku,$stock,$seconds) {
    Invoke-RestMethod "$base/api/create" -Headers $headers -Method Post -Body @{product=$sku;stock=$stock;delay=$seconds}
}
$live=Publish-DemoSale speaker 1 0
$next=Publish-DemoSale buds 2 $Delay
$time=[DateTimeOffset]::FromUnixTimeMilliseconds($next.Start).ToLocalTime().ToString('HH:mm:ss')
$state=Invoke-RestMethod "$base/api/state" -Headers $headers
Write-Host @"
$base
Buyer: $buyer
Admin: $admin
Password for both: $password
LIVE    speaker #$($live.ID) stock=1
$time buds    #$($next.ID) stock=2
AI configured: $([bool]$state.mode)
"@
