# Experimental CINEMOOD IVI A33 baseline vs instruction-cache DRAM benchmark.
# Requires prior successful Cinemood-DRAM-Init.ps1 -Apply in the same FEL session.
# Apply overwrites selected MiB of RAM starting at 0x48000000 and 0x50000000.
# Changes only SCTLR.I during native calls; restores and verifies original SCTLR.
# Firmware source: firmware/dramtest/bench-icache.c. Native module GPL-2.0-or-later.
param([switch]$Apply, [ValidateSet('Both','Baseline','ICache')][string]$Mode='Both', [ValidateSet('16','32','64','128')][int]$MiB=32)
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
$bytes = [Convert]::FromBase64String('8F8t6QIAAOtP8H/1b/B/9fCfvejwTy3pDNBN4gMKoONEwAPjAFCQ5QQAA+MAMJDlCAAD4wAgkOUMAAPjAGCQ5RAAA+MAcJDlFAAD4wCwkOUYAAPjAKCQ5TIOBOMAQKDjwR2g40UCROMAQIzlAACB5UwAA+MAMIDlUAAD4wAggOVUAAPjAGCA5VgAA+MAcIDlXAAD4wCwgOVg4APjZIAD42gAA+MAQI7lAZCg4wBAiOUAQIDlbAAD4xAfEe4AEIDlcBAD4wBAgeV0EAPjAECB5XgQA+MAQIHlfBAD4wCggeUAEJDlwg2g4wAQgOWEAAPjABCA5TIBBeNSAkTjAABV4QQAABoAAFPjAgAACgQAUuMBAFqTCwAAmgAwoONIAAPjAECO5QAwiOUAkIDlRQ4E408ERONP8H/1AACM5U/wf/UM0I3i8I+96AAAUuMJAAAKAQBH4qALsOHu//8afgN24wIDZpIAAFeR6v//igYAh+EDMADiAgAA6gcwoOEAAFbj5P//GgAAU+Pi//8aADAA4wBdAuPCMUDjAFFJ40wAk+UCkKDjBQBQ4fQAkwUOAVAD2P//GmAAk+UBCRDjwAKTFQEJEBPT//8KAAAC4/RYAePGAUDjQ1BA4wAAkOUFAFDhzP//GhAAA+PGAUDjCFCQ5QEAVePH//8aAACQ5QFQAOPwX0DjBQAA4AEAUOPB//8aAAAC48YBQOOUAJDlAQAQ47z//woDkKDjBQAB4wAAEeG4//8aAACT5QBTAeMFkKDjAFBJ4wUAUOGy//8aUACT5QNQAOMCUEDjBQBQ4a3//xooAJPlEVgB4wRQSeMFAFDhqP//GlQAk+UQUQLjBQBQ4aT//xpcAZPlAjAA4wAxSOMDAFDhADCg45///xpoMAPjEA8e7gEAWuMAAIPlEAAAGgAwoONP8H/1FT8H7k/wf/Vv8H/1wk2g4wEKgeNP8H/1EA8B7m/wf/UQXxHuAFCE5QBAlOUGkKDjAABU4QBAoONSAAAaAABS4xYAAAomAaDhT/B/9RJDhuIIAI3lJzGg4W/wf/UOD1XsAQBS4wAAjeUAUGXiBFCN5Q4AAAoFUobiAwBS4xoAABoAkKDjBABX4zMAADoEAJTkATBT4gQAheT7//8aLgAA6gCQoONv8H/1Dk9T7DMAAOoAkKDjBABX4ycAADoIAJ3lgCag4QgAneUCUCvgAiqC4gEwU+IAUCXgBFCE5AEAgOIIAI3l9v//GhsAAOoEAFLjAJCg4wVAoAEEAFfjFgAAOggAneWAJqDhCACd5QJQK+AEcJTkAFAl4AUAV+EHAAAaCACd5QIqguIEYIbiATBT4gEAgOIIAI3l8v//GgYAAOpwAAPjBJCg4wBggOV0AAPjAFCA5XgAA+MAcIDlAACd5QQgneVP8H/1AABw4m/wf/UOP1XsACDC4gNAkOACMKXgAQBa4wcAABpP8H/1EB8B7m/wf/UAAKDjT/B/9RUPB+5P8H/1b/B/9YQgA+MQDxHuAACC5QAAkuUBAFDhB5CgEyf//+o=')
$expectedHash = '9C2BF8D8B343E9C27DA03CB25452A96B77650A2295070DE0333AC088596EB69A'
if ($bytes.Length -ne 1148 -or (Digest $bytes) -ne $expectedHash) { throw 'Embedded payload verification failed.' }
$list = @(Invoke-Fel @('-l') | Where-Object { $_ -match '^\s*USB device\s+\d+:\d+' })
if ($list.Count -ne 1 -or $list[0] -notmatch 'Allwinner A33') { throw 'Expected exactly one A33 FEL device.' }
$ver = (Invoke-Fel @('ver')) -join ' '
if ($ver -notmatch 'soc=00001667\(A33\)') { throw 'Wrong SoC.' }
Write-Host $ver
$checks = [ordered]@{
    '0x01C20000'=@('FFFFFFFF','90001300')
    '0x01C20028'=@('FFFFFFFF','90041811')
    '0x01C20050'=@('FFFFFFFF','00020003')
    '0x01C20054'=@('FFFFFFFF','00002110')
    '0x01C2015C'=@('FFFFFFFF','81000002')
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
        throw 'Clock/DRAM profile differs from the verified 480 MHz session. Send the values; no configuration changed.'
    }
}
Write-Host '480 MHz CPU/DRAM controller preflight passed.'
if (!$Apply) {
    Write-Host ("No memory changed. Use -Apply to test {0} MiB in mode {1}, plus a copy area." -f $MiB,$Mode)
    return
}
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss-fff'
$payload = Join-Path $root "Cinemood-DRAM-ICache-payload-$stamp.bin"
$backup = Join-Path $root "Cinemood-DRAM-ICache-SRAM-backup-$stamp.bin"
$verify = Join-Path $root "Cinemood-DRAM-ICache-verify-$stamp.bin"
$request = Join-Path $root "Cinemood-DRAM-ICache-request-$stamp.bin"
$result = Join-Path $root "Cinemood-DRAM-ICache-result-$stamp.bin"
[IO.File]::WriteAllBytes($payload,$bytes)
Invoke-Fel @('read','0x2000','0x1100',$backup) | Out-Host
$orig = [IO.File]::ReadAllBytes($backup)
if ($orig.Length -ne 0x1100) { throw 'SRAM backup incomplete. No code dispatched.' }
Write-Host "SRAM backup: $backup"
$script:seq = Get-Random -Minimum 1 -Maximum 2000000000
$script:restoreSafe = $true
$script:freq = 0.0
$script:confirmedFreqReg = [uint32]0
$script:initialSctlr = $null
$overall = [Diagnostics.Stopwatch]::StartNew()
function Run-Block([uint32]$op,[uint32]$offset,[uint32]$length,[uint32]$seed,[uint32]$cacheMode) {
    $script:seq++
    [uint32[]]$fields = @((Hex32 '42525132'),[uint32]$script:seq,$op,$offset,$length,$seed,$cacheMode)
    $req = New-Object byte[] 28
    for ($i=0; $i -lt $fields.Count; $i++) {
        [Array]::Copy([BitConverter]::GetBytes($fields[$i]),0,$req,4*$i,4)
    }
    [IO.File]::WriteAllBytes($request,$req)
    Invoke-Fel @('write','0x3000',$request) | Out-Host
    $script:restoreSafe = $false
    $before = $overall.Elapsed.TotalSeconds
    Invoke-Fel @('exe','0x2000') | Out-Host
    Invoke-Fel @('read','0x3040','0x48',$result) | Out-Host
    $after = $overall.Elapsed.TotalSeconds
    $raw = [IO.File]::ReadAllBytes($result)
    if ($raw.Length -ne 72 -or [BitConverter]::ToUInt32($raw,0) -ne (Hex32 '42454E32') -or
        [BitConverter]::ToUInt32($raw,4) -ne (Hex32 '444F4E45')) { throw 'Missing native completion marker.' }
    for ($i=1; $i -le 5; $i++) {
        if ([BitConverter]::ToUInt32($raw,8+4*$i) -ne $fields[$i]) { throw 'Native result request echo mismatch.' }
    }
    if ([BitConverter]::ToUInt32($raw,60) -ne $cacheMode) { throw 'Native result mode mismatch.' }
    $saved = [BitConverter]::ToUInt32($raw,44)
    $active = [BitConverter]::ToUInt32($raw,64)
    $restored = [BitConverter]::ToUInt32($raw,68)
    if ($restored -ne $saved -or ($null -ne $script:initialSctlr -and $saved -ne $script:initialSctlr)) {
        throw ('SCTLR restoration/entry mismatch: original 0x{0:X8} active 0x{1:X8} restored 0x{2:X8}' -f $saved,$active,$restored)
    }
    $script:initialSctlr = $saved
    $script:restoreSafe = $true
    $status = [BitConverter]::ToUInt32($raw,8)
    if ($status -ne 0) {
        Write-Host ('STATUS {0} | OP {1} | SCTLR 0x{2:X8}' -f $status,$op,[BitConverter]::ToUInt32($raw,44))
        if ($status -eq 4) {
            $base = if ($op -eq 4) { 0x50000000 } else { 0x48000000 }
            $addr = $base + [BitConverter]::ToUInt32($raw,48)
            Write-Host ('MISMATCH addr 0x{0:X8} expected 0x{1:X8} actual 0x{2:X8}' -f $addr,([BitConverter]::ToUInt32($raw,52)),([BitConverter]::ToUInt32($raw,56)))
        }
        throw "Native status $status (1=request,2=controller,3=MMU/cache enabled,4=data mismatch,5=clock profile,6=I-cache enable,7=SCTLR restore)."
    }
    $expectedActive = if ($cacheMode) { $saved -bor 0x1000 } else { $saved }
    if ($active -ne $expectedActive) { throw 'Native active SCTLR did not match requested mode.' }
    $fr = [BitConverter]::ToUInt32($raw,40)
    if ($op -ne 0 -and $fr -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed during test.' }
    return [PSCustomObject]@{
        Ticks = [BitConverter]::ToUInt64($raw,32)
        Freq = $fr
        Sctlr = $saved
        Active = $active
        Restored = $restored
        Mid = (($before+$after)/2)
        Window = ($after-$before)
    }
}
function Run-Phase([string]$label,[string]$name,[uint32]$op,[uint32]$seed,[uint32]$cacheMode) {
    $ticks = 0.0
    $wall = [Diagnostics.Stopwatch]::StartNew()
    $blocks = $MiB / 8
    for ($i=0; $i -lt $blocks; $i++) {
        Write-Progress -Activity "$label / $name" -Status ("Block {0}/{1}" -f ($i+1),$blocks) -PercentComplete ($i*100/$blocks)
        $r = Run-Block $op ([uint32]($i*0x800000)) 0x800000 $seed $cacheMode
        if (!$r.Ticks) { throw 'Native timer did not advance.' }
        $ticks += [double]$r.Ticks
    }
    Write-Progress -Activity "$label / $name" -Completed
    $wall.Stop()
    $seconds = $ticks/$script:freq
    $rate = $MiB/$seconds
    Write-Host ('{0,-8} | {1,-16} | {2} MiB | {3:F3} s native | {4:F2} MiB/s | host {5:F2} s | OK' -f $label,$name,$MiB,$seconds,$rate,$wall.Elapsed.TotalSeconds)
    return $rate
}
try {
    Invoke-Fel @('write','0x2000',$payload) | Out-Host
    Invoke-Fel @('read','0x2000',('0x{0:X}' -f $bytes.Length),$verify) | Out-Host
    if ((Digest ([IO.File]::ReadAllBytes($verify))) -ne $expectedHash) { throw 'Payload verification failed.' }
    Write-Host 'Native code verified. Do not disconnect USB or run other FEL commands.'
    $a = Run-Block 0 0 0 0 0
    Start-Sleep -Seconds 3
    $b = Run-Block 0 0 0 0 0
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
    # Verify switching and restoration before touching external memory.
    if ($Mode -ne 'Baseline') {
        $p = Run-Block 0 0 0 0 1
        if ($p.Freq -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed in I-cache probe.' }
        Write-Host ('I-cache probe: SCTLR 0x{0:X8} -> 0x{1:X8} -> 0x{2:X8}' -f $p.Sctlr,$p.Active,$p.Restored)
    }
    Write-Host ("RAM ONLY: {0} MiB source at 0x48000000 and copy at 0x50000000." -f $MiB)
    Write-Host 'Scalar 32-bit access, MMU/D-cache off; read includes verification. Native timer excludes USB and cache transitions.'
    $baseSeed = [uint32](Get-Random -Minimum 1 -Maximum 2000000000)
    $rates = @{}
    $modes = if ($Mode -eq 'Both') { @(0,1) } elseif ($Mode -eq 'Baseline') { @(0) } else { @(1) }
    foreach ($m in $modes) {
        $label = if ($m -eq 0) { 'Baseline' } else { 'I-Cache' }
        $seed = if ($m -eq 0) { $baseSeed } else { [uint32]([uint32]::MaxValue - $baseSeed) }
        Write-Host ('{0} seed: 0x{1:X8}' -f $label,$seed)
        $rates[$label] = @(
            (Run-Phase $label 'Write pattern' 1 $seed $m)
            (Run-Phase $label 'Read/verify' 2 $seed $m)
            (Run-Phase $label 'Copy RAM to RAM' 3 $seed $m)
            (Run-Phase $label 'Verify copy' 4 $seed $m)
        )
    }
    if ($Mode -eq 'Both') {
        Write-Host 'Speedup I-Cache / Baseline:'
        $names = @('Write','Read/verify','Copy','Verify copy')
        for ($i=0;$i -lt 4;$i++) { Write-Host ('{0,-16} {1:F2}x' -f $names[$i],($rates['I-Cache'][$i]/$rates['Baseline'][$i])) }
    }
    Write-Host 'PASS: selected RAM patterns and copies verified. SCTLR restored after every native call. No SD commands sent.'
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
