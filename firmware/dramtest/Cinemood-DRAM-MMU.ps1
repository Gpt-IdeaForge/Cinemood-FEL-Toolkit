# Experimental CINEMOOD IVI A33 I-cache vs MMU + I-cache DRAM benchmark.
# Requires prior successful Cinemood-DRAM-Init.ps1 -Apply in the same FEL session.
# Apply overwrites selected MiB of RAM starting at 0x48000000 and 0x50000000.
# Temporarily uses a 16 KiB translation table at 0x47FFC000, backed up and restored.
# Restores SCTLR/TTBR0/TTBCR/DACR after every native call; D-cache remains off.
# Firmware source: firmware/dramtest/bench-mmu.c. Native module GPL-2.0-or-later.
param([switch]$Apply, [switch]$ProbeOnly, [ValidateSet('Both','ICache','MMU')][string]$Mode='Both', [ValidateSet('16','32','64','128')][int]$MiB=32)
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
$bytes = [Convert]::FromBase64String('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')
$expectedHash = '64EDD2C93477D4754113DFD19ECF75CDA24BA533F4D9B519A64134143CD7EC2D'
if ($bytes.Length -ne 2496 -or (Digest $bytes) -ne $expectedHash) { throw 'Embedded payload verification failed.' }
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
$payload = Join-Path $root "Cinemood-DRAM-MMU-payload-$stamp.bin"
$backup = Join-Path $root "Cinemood-DRAM-MMU-SRAM-backup-$stamp.bin"
$verify = Join-Path $root "Cinemood-DRAM-MMU-verify-$stamp.bin"
$tableBackup = Join-Path $root "Cinemood-DRAM-MMU-table-backup-$stamp.bin"
$tableVerify = Join-Path $root "Cinemood-DRAM-MMU-table-verify-$stamp.bin"
$request = Join-Path $root "Cinemood-DRAM-MMU-request-$stamp.bin"
$result = Join-Path $root "Cinemood-DRAM-MMU-result-$stamp.bin"
[IO.File]::WriteAllBytes($payload,$bytes)
Invoke-Fel @('read','0x2000','0x1100',$backup) | Out-Host
$orig = [IO.File]::ReadAllBytes($backup)
if ($orig.Length -ne 0x1100) { throw 'SRAM backup incomplete. No code dispatched.' }
Write-Host "SRAM backup: $backup"
$needTable = $Mode -ne 'ICache'
if ($needTable) {
    Invoke-Fel @('read','0x47FFC000','0x4000',$tableBackup) | Out-Host
    $origTable = [IO.File]::ReadAllBytes($tableBackup)
    if ($origTable.Length -ne 0x4000) { throw 'Translation table scratch backup incomplete. No code dispatched.' }
    Write-Host "Table scratch backup: $tableBackup"
}
$script:seq = Get-Random -Minimum 1 -Maximum 2000000000
$script:restoreSafe = $true
$script:freq = 0.0
$script:confirmedFreqReg = [uint32]0
$script:initialSctlr = $null
$script:initialTranslation = $null
$overall = [Diagnostics.Stopwatch]::StartNew()
function Run-Block([uint32]$op,[uint32]$offset,[uint32]$length,[uint32]$seed,[uint32]$cacheMode) {
    $script:seq++
    [uint32[]]$fields = @((Hex32 '42525133'),[uint32]$script:seq,$op,$offset,$length,$seed,$cacheMode)
    $req = New-Object byte[] 28
    for ($i=0; $i -lt $fields.Count; $i++) {
        [Array]::Copy([BitConverter]::GetBytes($fields[$i]),0,$req,4*$i,4)
    }
    [IO.File]::WriteAllBytes($request,$req)
    Invoke-Fel @('write','0x3000',$request) | Out-Host
    $script:restoreSafe = $false
    $before = $overall.Elapsed.TotalSeconds
    Invoke-Fel @('exe','0x2000') | Out-Host
    Invoke-Fel @('read','0x3040','0x80',$result) | Out-Host
    $after = $overall.Elapsed.TotalSeconds
    $raw = [IO.File]::ReadAllBytes($result)
    if ($raw.Length -ne 128 -or [BitConverter]::ToUInt32($raw,0) -ne (Hex32 '42454E33') -or
        [BitConverter]::ToUInt32($raw,4) -ne (Hex32 '444F4E45')) { throw 'Missing native completion marker.' }
    for ($i=1; $i -le 5; $i++) {
        if ([BitConverter]::ToUInt32($raw,8+4*$i) -ne $fields[$i]) { throw 'Native result request echo mismatch.' }
    }
    if ([BitConverter]::ToUInt32($raw,60) -ne $cacheMode) { throw 'Native result mode mismatch.' }
    $saved = [BitConverter]::ToUInt32($raw,44)
    $active = [BitConverter]::ToUInt32($raw,64)
    $restored = [BitConverter]::ToUInt32($raw,68)
    $cpsr = [BitConverter]::ToUInt32($raw,72)
    $sp = [BitConverter]::ToUInt32($raw,76)
    $ttbr = [BitConverter]::ToUInt32($raw,80)
    $ttbcr = [BitConverter]::ToUInt32($raw,84)
    $dacr = [BitConverter]::ToUInt32($raw,88)
    $activeTtbr = [BitConverter]::ToUInt32($raw,92)
    $activeTtbcr = [BitConverter]::ToUInt32($raw,96)
    $activeDacr = [BitConverter]::ToUInt32($raw,100)
    $restoredTtbr = [BitConverter]::ToUInt32($raw,104)
    $restoredTtbcr = [BitConverter]::ToUInt32($raw,108)
    $restoredDacr = [BitConverter]::ToUInt32($raw,112)
    $restoredCpsr = [BitConverter]::ToUInt32($raw,116)
    $tableCheck = [BitConverter]::ToUInt32($raw,120)
    $probeValue = [BitConverter]::ToUInt32($raw,124)
    $translation = ('{0:X8}/{1:X8}/{2:X8}' -f $ttbr,$ttbcr,$dacr)
    $translationAfter = ('{0:X8}/{1:X8}/{2:X8}' -f $restoredTtbr,$restoredTtbcr,$restoredDacr)
    if ($restored -ne $saved -or ($null -ne $script:initialSctlr -and $saved -ne $script:initialSctlr) -or
        $translationAfter -ne $translation -or ($null -ne $script:initialTranslation -and $translation -ne $script:initialTranslation) -or
        (($restoredCpsr -bxor $cpsr) -band 0x3ff)) {
        throw ('CPU restoration/entry mismatch: SCTLR {0:X8}/{1:X8}/{2:X8} translation {3} -> {4}' -f $saved,$active,$restored,$translation,$translationAfter)
    }
    $script:initialSctlr = $saved
    $script:initialTranslation = $translation
    $script:restoreSafe = $true
    $status = [BitConverter]::ToUInt32($raw,8)
    if ($status -ne 0) {
        Write-Host ('STATUS {0} | OP {1} | SCTLR 0x{2:X8}' -f $status,$op,[BitConverter]::ToUInt32($raw,44))
        if ($status -eq 4) {
            $base = if ($op -eq 4) { 0x50000000 } else { 0x48000000 }
            $addr = $base + [BitConverter]::ToUInt32($raw,48)
            Write-Host ('MISMATCH addr 0x{0:X8} expected 0x{1:X8} actual 0x{2:X8}' -f $addr,([BitConverter]::ToUInt32($raw,52)),([BitConverter]::ToUInt32($raw,56)))
        }
        Write-Host ('CPU state: CPSR 0x{0:X8} SP 0x{1:X8} TTBR0/TTBCR/DACR {2} table check {3}' -f $cpsr,$sp,$translation,$tableCheck)
        throw "Native status $status (1=request,2=controller,3=SCTLR,4=data mismatch,5=clock,6=I-cache,7=restore,8=CPU state,9=table,10=MMU config,11=MMU probe)."
    }
    $expectedActive = if ($cacheMode -eq 2) { $saved -bor 0x1001 } elseif ($cacheMode -eq 1) { $saved -bor 0x1000 } else { $saved }
    if ($active -ne $expectedActive) { throw 'Native active SCTLR did not match requested mode.' }
    if ($cacheMode -eq 2 -and ($activeTtbr -ne 0x47FFC000 -or $activeTtbcr -ne 0 -or $activeDacr -ne 1 -or $tableCheck -ne 2 -or $probeValue -ne 0x140E)) {
        throw 'MMU active register/table probe mismatch.'
    }
    $fr = [BitConverter]::ToUInt32($raw,40)
    if ($op -ne 0 -and $fr -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed during test.' }
    return [PSCustomObject]@{
        Ticks = [BitConverter]::ToUInt64($raw,32)
        Freq = $fr
        Sctlr = $saved
        Active = $active
        Restored = $restored
        CPSR = $cpsr
        SP = $sp
        Translation = $translation
        ActiveTranslation = ('{0:X8}/{1:X8}/{2:X8}' -f $activeTtbr,$activeTtbcr,$activeDacr)
        RestoredTranslation = $translationAfter
        TableCheck = $tableCheck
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
    Write-Host ('CPU: CPSR 0x{0:X8} SP 0x{1:X8} TTBR0/TTBCR/DACR {2}' -f $b.CPSR,$b.SP,$b.Translation)
    # Verify switching and restoration before touching benchmark buffers.
    $p = Run-Block 0 0 0 0 1
    if ($p.Freq -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed in I-cache probe.' }
    Write-Host ('I-cache probe: SCTLR 0x{0:X8} -> 0x{1:X8} -> 0x{2:X8}' -f $p.Sctlr,$p.Active,$p.Restored)
    if ($needTable) {
        $p = Run-Block 0 0 0 0 2
        if ($p.Freq -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed in MMU probe.' }
        Write-Host ('MMU probe: SCTLR 0x{0:X8} -> 0x{1:X8} -> 0x{2:X8}' -f $p.Sctlr,$p.Active,$p.Restored)
        Write-Host ('TTBR0/TTBCR/DACR {0} -> {1} -> {2} | table check {3}' -f $p.Translation,$p.ActiveTranslation,$p.RestoredTranslation,$p.TableCheck)
    }
    if ($ProbeOnly) { Write-Host 'PASS: processor mode probes; no benchmark buffers written.'; return }
    Write-Host ("RAM ONLY: {0} MiB source at 0x48000000 and copy at 0x50000000." -f $MiB)
    Write-Host 'Scalar 32-bit access, I-cache on, D-cache off; MMU mode uses Normal non-cacheable DRAM. Native timing excludes table setup and USB.'
    $baseSeed = [uint32](Get-Random -Minimum 1 -Maximum 2000000000)
    $rates = @{}
    $modes = if ($Mode -eq 'Both') { @(1,2) } elseif ($Mode -eq 'ICache') { @(1) } else { @(2) }
    foreach ($m in $modes) {
        $label = if ($m -eq 1) { 'I-Cache' } else { 'MMU+I' }
        $seed = if ($m -eq 1) { $baseSeed } else { [uint32]([uint32]::MaxValue - $baseSeed) }
        Write-Host ('{0} seed: 0x{1:X8}' -f $label,$seed)
        $rates[$label] = @(
            (Run-Phase $label 'Write pattern' 1 $seed $m)
            (Run-Phase $label 'Read/verify' 2 $seed $m)
            (Run-Phase $label 'Copy RAM to RAM' 3 $seed $m)
            (Run-Phase $label 'Verify copy' 4 $seed $m)
        )
    }
    if ($Mode -eq 'Both') {
        Write-Host 'Speedup MMU+I / I-Cache:'
        $names = @('Write','Read/verify','Copy','Verify copy')
        for ($i=0;$i -lt 4;$i++) { Write-Host ('{0,-16} {1:F2}x' -f $names[$i],($rates['MMU+I'][$i]/$rates['I-Cache'][$i])) }
    }
    Write-Host 'PASS: selected RAM patterns and copies verified. SCTLR and translation registers restored after every native call. No SD commands sent.'
} catch {
    Write-Warning "Benchmark interrupted: $_"
    throw
} finally {
    if ($script:restoreSafe) {
        if ($needTable) {
            Invoke-Fel @('write','0x47FFC000',$tableBackup) | Out-Host
            Invoke-Fel @('read','0x47FFC000','0x4000',$tableVerify) | Out-Host
            if ((Digest ([IO.File]::ReadAllBytes($tableVerify))) -ne (Digest $origTable)) { throw 'Translation table scratch restoration failed. Cold power-cycle.' }
            Write-Host 'Original table scratch restored and verified.'
        }
        Invoke-Fel @('write','0x2000',$backup) | Out-Host
        Invoke-Fel @('read','0x2000','0x1100',$verify) | Out-Host
        if ((Digest ([IO.File]::ReadAllBytes($verify))) -ne (Digest $orig)) { throw 'SRAM restore verification failed. Cold power-cycle.' }
        Write-Host 'Original SRAM restored and verified.'
    } else {
        Write-Warning 'Native return not confirmed. No SRAM restore or automatic retry. Cold power-cycle before a new attempt.'
    }
    Write-Host "Last raw result: $result"
}
