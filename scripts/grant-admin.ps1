param([Parameter(Mandatory=$true)][ValidateRange(1,2147483647)][int]$UserId)
$ErrorActionPreference='Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$sql = "UPDATE users SET admin=1 WHERE id=$UserId AND password_hash IS NOT NULL AND password_hash<>''; SELECT id,name,admin FROM users WHERE id=$UserId AND admin=1;"
docker compose exec -T mysql mysql -uflash -pflashlocal flashbuy -e $sql
if ($LASTEXITCODE) { throw 'Could not update role' }
Write-Host 'If a row was returned, sign out and sign in again to use the admin role.'
