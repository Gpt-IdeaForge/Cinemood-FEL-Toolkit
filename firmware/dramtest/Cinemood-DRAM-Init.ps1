# Experimental CINEMOOD IVI A33 DRAM controller initialization only.
# Source and build: experiment/dram, firmware/dramtest. Native code GPL-2.0-or-later.
# No external DRAM access by software, SD commands, or PMIC data-register writes.
# Run on the measured 1 GiB/DDR3 board only; preflight cannot identify the PCB.
param([switch]$Apply)
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$fel = Join-Path $root 'sunxi-fel.exe'
$init = Join-Path $root 'Cinemood-Init.ps1'
if (!(Test-Path -LiteralPath $fel -PathType Leaf) -or !(Test-Path -LiteralPath $init -PathType Leaf)) {
    throw 'Place this script beside sunxi-fel.exe and Cinemood-Init.ps1.'
}
function Invoke-Fel([string[]]$Arguments) {
    $out = & $fel @Arguments
    if ($LASTEXITCODE -ne 0) { throw ('FEL failed: ' + ($Arguments -join ' ')) }
    return $out
}
function Hex32($s){ return [Convert]::ToUInt32($s,16) }
function Read32([uint32]$addr) {
    $s = ((Invoke-Fel @('readl',('0x{0:X8}' -f $addr))) -join '').Trim()
    if($s -notmatch '^0x([0-9A-Fa-f]{8})$'){throw "Unexpected readl response: $s"}
    return (Hex32 $Matches[1])
}
$bytes = [Convert]::FromBase64String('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')
$sha = [Security.Cryptography.SHA256]::Create()
function Digest([byte[]]$b){return ([BitConverter]::ToString($sha.ComputeHash($b))).Replace('-','')}
$expectedHash = '8620117B677535A4164FFEF92D5AA8A35B9B2F9968A47385330295B99F5F6174'
if ($bytes.Length -ne 1540 -or (Digest $bytes) -ne $expectedHash) {throw 'Embedded native code failed SHA256/length verification.'}
$list = @(Invoke-Fel @('-l') | Where-Object {$_ -match '^\s*USB device\s+\d+:\d+'})
if($list.Count -ne 1 -or $list[0] -notmatch 'Allwinner A33'){throw 'Expected exactly one A33 FEL device.'}
$ver = (Invoke-Fel @('ver')) -join ' '
if($ver -notmatch 'soc=00001667\(A33\)'){throw 'Wrong SoC; no initialization.'}
Write-Host $ver
$baseline = [ordered]@{
    '01C20020'='00000003'; '01C2004C'='00001800'; '01C20060'='01000040';
    '01C202C0'='01000040'; '01C200F4'='00000001'; '01C200F8'='00000030';
    '01C200FC'='80000000'; '01C2015C'='81000002'
}
function Check-Baseline {
    foreach($k in $baseline.Keys){
        $v = Read32 (Hex32 $k)
        Write-Host ('0x{0} = 0x{1:X8}' -f $k,$v)
        if($v -ne (Hex32 $baseline[$k])){throw "Not the verified cold FEL profile at $k. Power-cycle before any new attempt."}
    }
}
Check-Baseline
# The user's working Android confirmed axp22_dcdc5 = 1350000 uV, enabled.
# Initializes only RSB for PMIC reading (existing project script).
. $init
$en = Read-PMIC 0x10
$dcdc = Read-PMIC 0x25
Write-Host ('PMIC 0x10 = 0x{0:X2}; 0x25 = 0x{1:X2}' -f $en,$dcdc)
if(($en -band 0x20) -eq 0 -or ($dcdc -band 0x1f) -ne 0x07){
    throw 'DCDC5 is not configured/enabled at 1.35 V. No DDR changes. Report the PMIC values.'
}
Write-Host 'DCDC5 configured at 1.35 V (not a measured voltage or proof of PCB wiring).'
if(!$Apply){Write-Host 'Preflight passed; no DRAM controller changes. Use -Apply for the experiment.'; return}
Check-Baseline
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss-fff'
$payload = Join-Path $root "Cinemood-DRAM-payload-$stamp.bin"
$backup = Join-Path $root "Cinemood-DRAM-SRAM-backup-$stamp.bin"
$verify = Join-Path $root "Cinemood-DRAM-verify-$stamp.bin"
$result = Join-Path $root "Cinemood-DRAM-result-$stamp.bin"
[IO.File]::WriteAllBytes($payload,$bytes)
Invoke-Fel @('read','0x2000','0x1100',$backup) | Out-Host
$orig = [IO.File]::ReadAllBytes($backup)
if($orig.Length -ne 0x1100){throw 'SRAM backup incomplete. No payload dispatched.'}
Write-Host "SRAM backup: $backup"
Invoke-Fel @('write','0x2000',$payload) | Out-Host
Invoke-Fel @('read','0x2000',('0x{0:X}' -f $bytes.Length),$verify) | Out-Host
if((Digest ([IO.File]::ReadAllBytes($verify))) -ne $expectedHash){
    throw 'SRAM verification failed; no code dispatched. Cold power-cycle before retry.'
}
Write-Host 'Native code verified. Do not disconnect USB or run another FEL command.'
try{
    Invoke-Fel @('exe','0x2000') | Out-Host
    Invoke-Fel @('read','0x3000','0x40',$result) | Out-Host
    $raw = [IO.File]::ReadAllBytes($result)
    if($raw.Length -ne 64 -or [BitConverter]::ToUInt32($raw,0) -ne (Hex32 '44524131') -or
       [BitConverter]::ToUInt32($raw,60) -ne (Hex32 '444F4E45')){
        throw 'Native result marker invalid or missing.'
    }
}catch{
    Write-Warning 'Execution/result could not be verified. No automatic retry or SRAM restore. Cold power-cycle and send the output.'
    throw
}
$names = @('MAGIC','STATUS','STAGE','WAIT_ADDR','WAIT_VAL','PLL_DDR1','DRAM_CLK','CR','PGSR0','STATR','MAER','ZQSR0','DX0GSR0','DX1GSR0','RESERVED','DONE')
for($i=0;$i -lt $names.Count;$i++){
    Write-Host ('{0,-12}: 0x{1:X8}' -f $names[$i],[BitConverter]::ToUInt32($raw,$i*4))
}
$status = [BitConverter]::ToUInt32($raw,4)
Write-Host "Raw result: $result"
Invoke-Fel @('write','0x2000',$backup) | Out-Host
Invoke-Fel @('read','0x2000','0x1100',$verify) | Out-Host
if((Digest ([IO.File]::ReadAllBytes($verify))) -ne (Digest $orig)){throw 'SRAM restoration could not be verified. Cold power-cycle.'}
Write-Host 'Original SRAM restored and verified.'
if($status -ne 0){Write-Warning 'Controller initialization did not complete. Do not retry without a cold reset.'}
else {Write-Host 'Controller initialized; external memory has NOT been tested. Keep device in FEL and send results.'}
