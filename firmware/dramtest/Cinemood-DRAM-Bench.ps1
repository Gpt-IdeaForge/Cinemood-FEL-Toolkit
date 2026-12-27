# Experimental CINEMOOD IVI A33 native DRAM benchmark.
# Requires prior successful Cinemood-DRAM-Init.ps1 -Apply in the same FEL session.
# Apply overwrites RAM ONLY: 0x48000000..0x57FFFFFF (128 MiB source + 128 MiB copy).
# Firmware source: firmware/dramtest/bench.c. Native module GPL-2.0-or-later.
param([switch]$Apply)
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$fel = Join-Path $root 'sunxi-fel.exe'
if (!(Test-Path -LiteralPath $fel -PathType Leaf)) { throw 'Place this script beside sunxi-fel.exe.' }
if (Get-Process -Name 'sunxi-fel' -ErrorAction SilentlyContinue) { throw 'Another sunxi-fel process is running. Stop it before the test.' }
function Invoke-Fel([string[]]$Arguments) {
    $out = & $fel @Arguments
    if ($LASTEXITCODE -ne 0) { throw ('FEL failed: ' + ($Arguments -join ' ')) }
    return $out
}
function Hex32($s) { return [Convert]::ToUInt32($s,16) }
function Read32([string]$addr) {
    $s = ((Invoke-Fel @('readl',$addr)) -join '').Trim()
    if ($s -notmatch '^0x([0-9A-Fa-f]{8})$') { throw "Unexpected readl response: $s" }
    return (Hex32 $Matches[1])
}
$sha = [Security.Cryptography.SHA256]::Create()
function Digest([byte[]]$b) { return ([BitConverter]::ToString($sha.ComputeHash($b))).Replace('-','') }
$bytes = [Convert]::FromBase64String('8F8t6QIAAOtP8H/1b/B/9fCfvejwQy3pA+qg44xin+UAQKDjAFCe5QQwnuUIIJ7lDACe5RAQnuUUwJ7lRECO5UBgjuVMMI7lUCCO5VQAjuVYEI7lXMCO5WBAjuVkQI7laECO5RBvEe4TP2/hbGCO5aMyoOFwQI7ldECO5XhAjuV8QI7lKOKf5Q4AVeEBMIMTBABS4wEwg4MEAFPhBDCgEUYAABoEAFLhNwAAGgEwkOECMKARQQAAGvjhn+X4MZ/lTECe5QMAVOF0AAAa9DCe5Q4BU+NxAAAaYDCe5QE5E+JvAAAKwDKe5QE5E+JsAAAKyDGf5ULqjuIAQJ7lAwBU4WYAABq4MZ/lGECT5QEAVONiAAAaEECT5agxn+UEMAPgAQBT410AABqUMJ7lATAT4lsAAAoDOqDjbOCT5QXgHuIAMKATAyCgEwMQoBEFAAAaEE8e7mhAg+UAAFLjGgAAGm/wf/UOP1HsAwqg42AwgOVkEIDlSCCA5U/wf/VIMZ/lRDCA5U/wf/Xwg73oAeBB4n4DcOMCBV6TAOCgIwHgoDMOMKAhBQAAKgLjYOIOAFHhAgAAigHggOEDAB7jvf//CgMQoOEBIKDj5v//6hJjgOJP8H/1b/B/9Q5fVOwgMaDhAQBS4yERoOEBEIMAGgAACgMAUuMBEYYAIwAACgEQg+AEAFLjBWKAAgAgoOMDAFHhEwAACgNwLOAEkILiAoCW54N2J+ABMIPiCABX4RkAAAoCIIDgAzqg4wTgoONwIIPldHCD5XiAg+UFAADqAyAs4IMmIuABMIPiBCCG5AMAUeH5//8aT/B/9W/wf/UOP1HsBTBT4A4goOEEEMHguf//6gIzhuIEIJbkACCD5QEAVuH6//8a8v//6gkgoOHa///qADCg4wMQoOECIKDjrf//6jFORUIxUVJCAADCAQAtAJH0GEMAADDGAQEA8A9FTk9E')
$expectedHash = 'AA20E7B1B5A5605BB4E329481A55B3F69C0D061E58E36FDB666BCB8717EEBA1F'
if ($bytes.Length -ne 720 -or (Digest $bytes) -ne $expectedHash) { throw 'Embedded payload verification failed.' }
$list = @(Invoke-Fel @('-l') | Where-Object { $_ -match '^\s*USB device\s+\d+:\d+' })
if ($list.Count -ne 1 -or $list[0] -notmatch 'Allwinner A33') { throw 'Expected exactly one A33 FEL device.' }
$ver = (Invoke-Fel @('ver')) -join ' '
if ($ver -notmatch 'soc=00001667\(A33\)') { throw 'Wrong SoC.' }
Write-Host $ver
$checks = [ordered]@{
    '0x01C2004C'=@('FFFFFFFF','91002D00')
    '0x01C200F4'=@('FFFFFFFF','80000003')
    '0x01C20060'=@('00004000','00004000')
    '0x01C202C0'=@('00004000','00004000')
    '0x01C62000'=@('FFFFFFFF','004318F4')
    '0x01C63018'=@('FFFFFFFF','00000001')
    '0x01C63010'=@('0FF00001','00000001')
    '0x01C62094'=@('00000001','00000001')
}
foreach ($addr in $checks.Keys) {
    $v = Read32 $addr
    Write-Host ('{0} = 0x{1:X8}' -f $addr,$v)
    if (($v -band (Hex32 $checks[$addr][0])) -ne (Hex32 $checks[$addr][1])) {
        throw 'DRAM is not in the verified initialized state. Cold-start FEL and run Cinemood-DRAM-Init.ps1 -Apply first.'
    }
}
Write-Host 'DRAM controller preflight passed.'
if (!$Apply) {
    Write-Host 'No memory changed. Use -Apply to test 128 MiB plus a 128 MiB copy area.'
    return
}
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss-fff'
$payload = Join-Path $root "Cinemood-DRAM-Bench-payload-$stamp.bin"
$backup = Join-Path $root "Cinemood-DRAM-Bench-SRAM-backup-$stamp.bin"
$verify = Join-Path $root "Cinemood-DRAM-Bench-verify-$stamp.bin"
$request = Join-Path $root "Cinemood-DRAM-Bench-request-$stamp.bin"
$result = Join-Path $root "Cinemood-DRAM-Bench-result-$stamp.bin"
[IO.File]::WriteAllBytes($payload,$bytes)
Invoke-Fel @('read','0x2000','0x1100',$backup) | Out-Host
$orig = [IO.File]::ReadAllBytes($backup)
if ($orig.Length -ne 0x1100) { throw 'SRAM backup incomplete. No code dispatched.' }
Write-Host "SRAM backup: $backup"
$script:seq = Get-Random -Minimum 1 -Maximum 2000000000
$script:restoreSafe = $true
$script:freq = 0.0
$script:confirmedFreqReg = [uint32]0
$overall = [Diagnostics.Stopwatch]::StartNew()
function Run-Block([uint32]$op,[uint32]$offset,[uint32]$length,[uint32]$seed) {
    $script:seq++
    [uint32[]]$fields = @((Hex32 '42525131'),[uint32]$script:seq,$op,$offset,$length,$seed)
    $req = New-Object byte[] 24
    for ($i=0; $i -lt $fields.Count; $i++) {
        [Array]::Copy([BitConverter]::GetBytes($fields[$i]),0,$req,4*$i,4)
    }
    [IO.File]::WriteAllBytes($request,$req)
    Invoke-Fel @('write','0x3000',$request) | Out-Host
    $script:restoreSafe = $false
    $before = $overall.Elapsed.TotalSeconds
    Invoke-Fel @('exe','0x2000') | Out-Host
    Invoke-Fel @('read','0x3040','0x40',$result) | Out-Host
    $after = $overall.Elapsed.TotalSeconds
    $raw = [IO.File]::ReadAllBytes($result)
    if ($raw.Length -ne 64 -or [BitConverter]::ToUInt32($raw,0) -ne (Hex32 '42454E31') -or
        [BitConverter]::ToUInt32($raw,4) -ne (Hex32 '444F4E45')) { throw 'Missing native completion marker.' }
    for ($i=1; $i -le 5; $i++) {
        if ([BitConverter]::ToUInt32($raw,8+4*$i) -ne $fields[$i]) { throw 'Native result request echo mismatch.' }
    }
    $script:restoreSafe = $true
    $status = [BitConverter]::ToUInt32($raw,8)
    if ($status -ne 0) {
        Write-Host ('STATUS {0} | OP {1} | SCTLR 0x{2:X8}' -f $status,$op,[BitConverter]::ToUInt32($raw,44))
        if ($status -eq 4) {
            $base = if ($op -eq 4) { 0x50000000 } else { 0x48000000 }
            $addr = $base + [BitConverter]::ToUInt32($raw,48)
            Write-Host ('MISMATCH addr 0x{0:X8} expected 0x{1:X8} actual 0x{2:X8}' -f $addr,([BitConverter]::ToUInt32($raw,52)),([BitConverter]::ToUInt32($raw,56)))
        }
        throw "Native status $status (1=request,2=controller,3=MMU/cache enabled,4=data mismatch)."
    }
    $fr = [BitConverter]::ToUInt32($raw,40)
    if ($op -ne 0 -and $fr -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed during test.' }
    return [PSCustomObject]@{
        Ticks = [BitConverter]::ToUInt64($raw,32)
        Freq = $fr
        Sctlr = [BitConverter]::ToUInt32($raw,44)
        Mid = (($before+$after)/2)
        Window = ($after-$before)
    }
}
function Run-Phase([string]$name,[uint32]$op,[uint32]$seed) {
    $ticks = 0.0
    $wall = [Diagnostics.Stopwatch]::StartNew()
    for ($i=0; $i -lt 16; $i++) {
        Write-Progress -Activity $name -Status ("Block {0}/16" -f ($i+1)) -PercentComplete ($i*100/16)
        $r = Run-Block $op ([uint32]($i*0x800000)) 0x800000 $seed
        if (!$r.Ticks) { throw 'Native timer did not advance.' }
        $ticks += [double]$r.Ticks
    }
    Write-Progress -Activity $name -Completed
    $wall.Stop()
    $seconds = $ticks/$script:freq
    Write-Host ('{0,-22} | 128 MiB | {1:F3} s native | {2:F2} MiB/s | host {3:F2} s | OK' -f $name,$seconds,(128/$seconds),$wall.Elapsed.TotalSeconds)
}
try {
    Invoke-Fel @('write','0x2000',$payload) | Out-Host
    Invoke-Fel @('read','0x2000',('0x{0:X}' -f $bytes.Length),$verify) | Out-Host
    if ((Digest ([IO.File]::ReadAllBytes($verify))) -ne $expectedHash) { throw 'Payload verification failed.' }
    Write-Host 'Native code verified. Do not disconnect USB or run other FEL commands.'
    $a = Run-Block 0 0 0 0
    Start-Sleep -Seconds 3
    $b = Run-Block 0 0 0 0
    if ($a.Freq -ne $b.Freq -or $b.Ticks -le $a.Ticks) { throw 'ARM physical counter is not advancing or CNTFRQ changed. No DRAM data written.' }
    $measured = [double]($b.Ticks-$a.Ticks)/($b.Mid-$a.Mid)
    if ($measured -lt 100000 -or $measured -gt 1000000000) { throw 'Implausible counter rate. No DRAM data written.' }
    $script:confirmedFreqReg = $b.Freq
    # In FEL CNTFRQ may be unset. Calibrate with the host's monotonic clock.
    if ($b.Freq -and [Math]::Abs($measured/$b.Freq-1) -lt 0.05) {
        $script:freq = [double]$b.Freq
        $method = 'CNTFRQ, host cross-check'
    } else {
        $script:freq = $measured
        $method = 'estimated from host clock'
    }
    Write-Host ('SCTLR 0x{0:X8} | CNTFRQ {1} Hz | host estimate {2:F0} Hz' -f $b.Sctlr,$b.Freq,$measured)
    Write-Host ('Timer: {0:F0} Hz ({1}); probe USB windows {2:F3}/{3:F3} s' -f $script:freq,$method,$a.Window,$b.Window)
    Write-Host 'RAM ONLY: source 0x48000000..0x4FFFFFFF; copy 0x50000000..0x57FFFFFF.'
    Write-Host 'Uncached scalar 32-bit access; read includes pattern verification. Copy speed counts destination bytes.'
    $p1 = Hex32 '55AA55AA'
    $p2 = Hex32 'AA55AA55'
    Run-Phase 'Write pattern 1' 1 $p1
    Run-Phase 'Read/verify pattern 1' 2 $p1
    Run-Phase 'Write pattern 2' 1 $p2
    Run-Phase 'Read/verify pattern 2' 2 $p2
    Run-Phase 'Copy RAM to RAM' 3 $p2
    Run-Phase 'Read/verify copy' 4 $p2
    Write-Host 'PASS: both 128 MiB patterns and the 128 MiB copy verified. No SD commands sent.'
} catch {
    Write-Warning "Benchmark interrupted: $_"
    throw
} finally {
    if ($script:restoreSafe) {
        Invoke-Fel @('write','0x2000',$backup) | Out-Host
        Invoke-Fel @('read','0x2000','0x1100',$verify) | Out-Host
        if ((Digest ([IO.File]::ReadAllBytes($verify))) -ne (Digest $orig)) { throw 'SRAM restore verification failed. Cold power-cycle.' }
        Write-Host 'Original SRAM restored and verified.'
    } else {
        Write-Warning 'Native return not confirmed. No SRAM restore or automatic retry. Cold power-cycle before a new attempt.'
    }
    Write-Host "Last raw result: $result"
}
