# V3: separate optimized kernels; untested on hardware.
# Requires prior successful Cinemood-DRAM-Init.ps1 -Apply in the same FEL session.
# Apply overwrites selected MiB of RAM starting at 0x48000000 and 0x50000000.
# Temporarily uses a 20 KiB L1/L2 table scratch at 0x47FFB000, backed up and restored.
# Restores SCTLR/TTBR0/TTBCR/DACR after every native call; D-cache cleaned and disabled before return.
# Firmware source: bench-dcache-v3.c. Native module GPL-2.0-or-later.
param([switch]$Apply, [switch]$ProbeOnly, [switch]$EnableSmp, [ValidateSet('All','Both','ICache','MMU','DCache')][string]$Mode='All', [ValidateSet('16','32','64','128')][int]$MiB=32)
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$fel = Join-Path $root 'sunxi-fel.exe'
if (!(Test-Path -LiteralPath $fel -PathType Leaf)) { throw 'Place this script beside sunxi-fel.exe.' }
if (Get-Process -Name 'sunxi-fel' -ErrorAction SilentlyContinue) { throw 'Another sunxi-fel process is running. Stop it before the test.' }
function Invoke-Fel([string[]]$Arguments) {
    $out = if ($script:deviceAddress) { & $fel -d $script:deviceAddress @Arguments } else { & $fel @Arguments }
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
$expectedHash = '5D5B0F37360AD3AA45801F441609A218CFF10FA39BFA38D758A41C6B55317017'
if ($bytes.Length -ne 3736 -or $bytes.Length -gt 8192 -or (Digest $bytes) -ne $expectedHash) { throw 'Embedded payload verification failed.' }
$list = @(Invoke-Fel @('-l') | Where-Object { $_ -match '^\s*USB device\s+\d+:\d+' })
if ($list.Count -ne 1 -or $list[0] -notmatch 'Allwinner A33') { throw 'Expected exactly one A33 FEL device.' }
if ($list[0] -notmatch '^\s*USB device\s+(\d+:\d+)') { throw 'FEL USB address not found.' }
$script:deviceAddress = $Matches[1]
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
$payload = Join-Path $root "Cinemood-DRAM-DCache-V3-payload-$stamp.bin"
$backup = Join-Path $root "Cinemood-DRAM-DCache-V3-SRAM-backup-$stamp.bin"
$verify = Join-Path $root "Cinemood-DRAM-DCache-V3-verify-$stamp.bin"
$tableBackup = Join-Path $root "Cinemood-DRAM-DCache-V3-table-backup-$stamp.bin"
$tableVerify = Join-Path $root "Cinemood-DRAM-DCache-V3-table-verify-$stamp.bin"
$request = Join-Path $root "Cinemood-DRAM-DCache-V3-request-$stamp.bin"
$result = Join-Path $root "Cinemood-DRAM-DCache-V3-result-$stamp.bin"
[IO.File]::WriteAllBytes($payload,$bytes)
Invoke-Fel @('read','0x2000','0x2500',$backup) | Out-Host
$orig = [IO.File]::ReadAllBytes($backup)
if ($orig.Length -ne 0x2500) { throw 'SRAM backup incomplete. No code dispatched.' }
Write-Host "SRAM backup: $backup"
$needTable = $Mode -ne 'ICache'
if ($needTable) {
    Invoke-Fel @('read','0x47FFB000','0x5000',$tableBackup) | Out-Host
    $origTable = [IO.File]::ReadAllBytes($tableBackup)
    if ($origTable.Length -ne 0x5000) { throw 'Translation table scratch backup incomplete. No code dispatched.' }
    Write-Host "Table scratch backup: $tableBackup"
}
$script:seq = Get-Random -Minimum 1 -Maximum 2000000000
$script:restoreSafe = $true
$script:freq = 0.0
$script:confirmedFreqReg = [uint32]0
$script:initialSctlr = $null
$script:initialTranslation = $null
$script:initialActlr = $null
$overall = [Diagnostics.Stopwatch]::StartNew()
function Run-Block([uint32]$op,[uint32]$offset,[uint32]$length,[uint32]$seed,[uint32]$cacheMode) {
    $script:seq++
    [uint32[]]$fields = @((Hex32 '42525134'),[uint32]$script:seq,$op,$offset,$length,$seed,$cacheMode)
    $req = New-Object byte[] 28
    for ($i=0; $i -lt $fields.Count; $i++) {
        [Array]::Copy([BitConverter]::GetBytes($fields[$i]),0,$req,4*$i,4)
    }
    [IO.File]::WriteAllBytes($request,$req)
    Invoke-Fel @('write','0x4000',$request) | Out-Host
    $script:restoreSafe = $false
    $before = $overall.Elapsed.TotalSeconds
    $entry = '0x2000'
    Invoke-Fel @('exe',$entry) | Out-Host
    Invoke-Fel @('read','0x4040','0xC0',$result) | Out-Host
    $after = $overall.Elapsed.TotalSeconds
    $raw = [IO.File]::ReadAllBytes($result)
    if ($raw.Length -ne 192 -or [BitConverter]::ToUInt32($raw,0) -ne (Hex32 '42454E34') -or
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
    $actlrBefore = [BitConverter]::ToUInt32($raw,132)
    $actlrAfter = [BitConverter]::ToUInt32($raw,136)
    $maskedCpsr = [BitConverter]::ToUInt32($raw,156)
    $tableCheck = [BitConverter]::ToUInt32($raw,120)
    $probeValue = [BitConverter]::ToUInt32($raw,124)
    $translation = ('{0:X8}/{1:X8}/{2:X8}' -f $ttbr,$ttbcr,$dacr)
    $translationAfter = ('{0:X8}/{1:X8}/{2:X8}' -f $restoredTtbr,$restoredTtbcr,$restoredDacr)
    if ($restored -ne $saved -or ($null -ne $script:initialSctlr -and $saved -ne $script:initialSctlr) -or
        $translationAfter -ne $translation -or ($null -ne $script:initialTranslation -and $translation -ne $script:initialTranslation) -or
        (($restoredCpsr -bxor $cpsr) -band 0x3ff) -or ($maskedCpsr -band 0xC0) -ne 0xC0 -or ($op -ne 8 -and $actlrBefore -ne $actlrAfter) -or ($null -ne $script:initialActlr -and $actlrBefore -ne $script:initialActlr)) {
        throw ('CPU restoration/entry mismatch: SCTLR {0:X8}/{1:X8}/{2:X8} translation {3} -> {4}' -f $saved,$active,$restored,$translation,$translationAfter)
    }
    $script:initialSctlr = $saved
    $script:initialTranslation = $translation
    $script:initialActlr = $actlrAfter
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
        throw "Native status $status (1=request,2=controller,3=SCTLR,4=data mismatch,5=clock,6=I-cache,7=restore,8=CPU state,9=table,10=MMU config,11=MMU probe,12=ACTLR SMP)."
    }
    $expectedActive = if ($cacheMode -eq 3) { $saved -bor 0x1005 } elseif ($cacheMode -eq 2) { $saved -bor 0x1001 } elseif ($cacheMode -eq 1) { $saved -bor 0x1000 } else { $saved }
    if ($active -ne $expectedActive) { throw 'Native active SCTLR did not match requested mode.' }
    if ($cacheMode -ge 2 -and ($activeTtbr -ne 0x47FFC000 -or $activeTtbcr -ne 0 -or $activeDacr -ne 1 -or $tableCheck -ne 2 -or $probeValue -ne 0x47FFB001 -or [BitConverter]::ToUInt32($raw,172) -ne 0x225E -or [BitConverter]::ToUInt32($raw,176) -ne 0x4053 -or [BitConverter]::ToUInt32($raw,180) -ne $(if ($cacheMode -eq 3) { 0x4800141E } else { 0x48001412 }))) {
        throw 'MMU active register/table probe mismatch.'
    }
    $fr = [BitConverter]::ToUInt32($raw,40)
    if ($op -ne 0 -and $op -ne 8 -and $fr -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed during test.' }
    return [PSCustomObject]@{
        Ticks = [BitConverter]::ToUInt64($raw,32)
        CleanTicks = [BitConverter]::ToUInt32($raw,128)
        ACTLR = $actlrBefore
        ACTLRAfter = $actlrAfter
        MIDR = [BitConverter]::ToUInt32($raw,140)
        MPIDR = [BitConverter]::ToUInt32($raw,144)
        CLIDR = [BitConverter]::ToUInt32($raw,148)
        CTR = [BitConverter]::ToUInt32($raw,152)
        MaskedCPSR = $maskedCpsr
        RestoredCPSR = $restoredCpsr
        L1D = [BitConverter]::ToUInt32($raw,160)
        L1I = [BitConverter]::ToUInt32($raw,164)
        L2 = [BitConverter]::ToUInt32($raw,168)
        HotTicks = [BitConverter]::ToUInt64($raw,184)
        Checksum = [BitConverter]::ToUInt32($raw,56)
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
    $cleanTicks = 0.0
    [uint32]$checksum = 0
    $wall = [Diagnostics.Stopwatch]::StartNew()
    $blocks = $MiB / 8
    for ($i=0; $i -lt $blocks; $i++) {
        Write-Progress -Activity "$label / $name" -Status ("Block {0}/{1}" -f ($i+1),$blocks) -PercentComplete ($i*100/$blocks)
        $r = Run-Block $op ([uint32]($i*0x800000)) 0x800000 $seed $cacheMode
        if (!$r.Ticks) { throw 'Native timer did not advance.' }
        $ticks += [double]$r.Ticks
        $cleanTicks += [double]$r.CleanTicks
        $checksum = $checksum -bxor $r.Checksum
    }
    Write-Progress -Activity "$label / $name" -Completed
    $wall.Stop()
    $seconds = $ticks/$script:freq
    $rate = $MiB/$seconds
    Write-Host ('{0,-8} | {1,-16} | {2} MiB | {3:F3} s native | {4:F2} MiB/s | host {5:F2} s | OK' -f $label,$name,$MiB,$seconds,$rate,$wall.Elapsed.TotalSeconds)
    if ($cleanTicks -gt 0 -and $op -in @(1,3,6)) {
        $cleanSeconds = $cleanTicks/$script:freq
        Write-Host ("  Clean+invalidate: {0:F6} s | including clean: {1:F2} MiB/s" -f $cleanSeconds,($MiB/($seconds+$cleanSeconds)))
    }
    if ($op -eq 5) { Write-Host ("  Raw XOR: 0x{0:X8} (not an integrity check)" -f $checksum) }
    if ($cleanTicks -gt 0 -and $op -in @(1,3,6)) { return ($MiB/($seconds+$cleanTicks/$script:freq)) }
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
    Write-Host ('MIDR 0x{0:X8} | MPIDR 0x{1:X8} | ACTLR 0x{2:X8} | SMP={3}' -f $b.MIDR,$b.MPIDR,$b.ACTLR,[bool]($b.ACTLR -band 0x40))
    Write-Host ('CLIDR 0x{0:X8} CTR 0x{1:X8} | CCSIDR L1D/L1I/L2: {2:X8}/{3:X8}/{4:X8}' -f $b.CLIDR,$b.CTR,$b.L1D,$b.L1I,$b.L2)
    Write-Host ('CPSR before/masked/restored: {0:X8}/{1:X8}/{2:X8}' -f $b.CPSR,$b.MaskedCPSR,$b.RestoredCPSR)
    function Cache-KiB([uint32]$g) {
        return (([Math]::Pow(2,($g -band 7)+4) * ((($g -shr 3) -band 1023)+1) * ((($g -shr 13) -band 32767)+1))/1024)
    }
    if (($b.CLIDR -band 7) -in @(2,3,4)) { Write-Host ('L1D/unified: {0} KiB' -f (Cache-KiB $b.L1D)) }
    if (($b.CLIDR -band 7) -in @(1,3)) { Write-Host ('L1I: {0} KiB' -f (Cache-KiB $b.L1I)) }
    if ((($b.CLIDR -shr 3) -band 7) -in @(2,3,4)) { Write-Host ('L2: {0} KiB' -f (Cache-KiB $b.L2)) }
    if (!($b.ACTLR -band 0x40)) {
        if (!$EnableSmp) {
            Write-Warning 'ACTLR.SMP=0. Cache/MMU tests skipped; no benchmark buffers written. To explicitly enable SMP for this FEL session, use -Apply -EnableSmp -ProbeOnly first.'
            return
        }
        Write-Warning 'Explicit SMP enable: ACTLR bit 6 will REMAIN set until reset/power cycle; it is not cleared by this script.'
        $p = Run-Block 8 0 0 0 0
        if ($p.ACTLRAfter -ne ($p.ACTLR -bor 0x40)) { throw 'ACTLR SMP enable not confirmed.' }
        Write-Host ('ACTLR: 0x{0:X8} -> 0x{1:X8}' -f $p.ACTLR,$p.ACTLRAfter)
    }
    $p = Run-Block 0 0 0 0 0
    if (!($p.ACTLR -band 0x40)) { throw 'ACTLR SMP not enabled.' }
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
    if ($Mode -in @('All','DCache')) {
        $p = Run-Block 0 0 0 0 3
        if ($p.Freq -ne $script:confirmedFreqReg) { throw 'CNTFRQ changed in D-cache probe.' }
        Write-Host ('D-cache probe: SCTLR 0x{0:X8} -> 0x{1:X8} -> 0x{2:X8}' -f $p.Sctlr,$p.Active,$p.Restored)
    }
    if ($ProbeOnly) { Write-Host 'PASS: processor mode probes; no benchmark buffers written.'; return }
    Write-Host ("RAM ONLY: {0} MiB source at 0x48000000 and copy at 0x50000000." -f $MiB)
    Write-Host 'Scalar 32-bit access. Writes/copies include a single final cache clean in speedup comparison; source and destination verified via NC mapping. 8 KiB repeated-read test. Timing excludes table setup and USB.'
    $baseSeed = [uint32](Get-Random -Minimum 1 -Maximum 2000000000)
    $rates = @{}
    $modes = if ($Mode -eq 'All') { @(0,1,2,3) } elseif ($Mode -eq 'DCache') { @(3) } elseif ($Mode -eq 'Both') { @(1,2) } elseif ($Mode -eq 'ICache') { @(1) } else { @(2) }
    $ncMode = if ($needTable) { 2 } else { 0 }
    $hotRates = @{}
    foreach ($m in $modes) {
        $label = @('Baseline','I-Cache','MMU+I','MMU+I+D')[$m]
        # Distinct and complementary poison values per mode.
        $seed = [uint32]($baseSeed + 65537*$m)
        $poison = [uint32]([uint32]::MaxValue - $seed)
        $sourcePoison = [uint32]($poison -bxor 0x55555555)
        Write-Host ('{0} seed: 0x{1:X8} | dst poison: 0x{2:X8}' -f $label,$seed,$poison)
        # Pre-poison source in NC mode and confirm; a no-op write cannot pass even in DCache-only runs.
        $null = Run-Phase 'DRAM-NC' 'Poison source' 1 $sourcePoison $ncMode
        $null = Run-Phase 'DRAM-NC' 'Verify source poison' 2 $sourcePoison $ncMode
        $w = Run-Phase $label 'Write pattern' 1 $seed $m
        $null = Run-Phase 'DRAM-NC' 'Verify source' 2 $seed $ncMode
        $r = Run-Phase $label 'Read/verify' 2 $seed $m
        $null = Run-Phase 'DRAM-NC' 'Poison destination' 6 $poison $ncMode
        $null = Run-Phase 'DRAM-NC' 'Verify dst poison' 4 $poison $ncMode
        $copy = Run-Phase $label 'Copy RAM to RAM' 3 $seed $m
        $null = Run-Phase 'DRAM-NC' 'Verify copy' 4 $seed $ncMode
        $v = Run-Phase $label 'Verify copy' 4 $seed $m
        $rates[$label] = @($w,$r,$copy,$v)
        $null = Run-Phase $label 'Read raw XOR' 5 $seed $m
        $h = Run-Block 7 0 8192 $seed $m
        if (!$h.Ticks -or !$h.HotTicks) { throw 'Hot cache timer did not advance.' }
        $cold = (8192/1MB)/($h.Ticks/$script:freq)
        $hot = (8192*64/1MB)/($h.HotTicks/$script:freq)
        $hotRates[$label] = $hot
        Write-Host ('{0} | 8 KiB first pass {1:F2} MiB/s | next 64 passes {2:F2} MiB/s' -f $label,$cold,$hot)
    }
    if ($Mode -eq 'All') {
        $gain = $hotRates['MMU+I+D']/$hotRates['MMU+I']
        Write-Host ('Hot 8 KiB D-cache / NC ratio: {0:F2}x (empirical, not a PMU hit count)' -f $gain)
        if ($gain -lt 1.5) { Write-Warning 'D-cache acceleration was not clearly demonstrated; inspect ACTLR and cache settings.' }
    }
    if ($Mode -in @('Both','All')) {
        Write-Host 'Speedup MMU+I / I-Cache:'
        $names = @('Write','Read/verify','Copy','Verify copy')
        for ($i=0;$i -lt 4;$i++) { Write-Host ('{0,-16} {1:F2}x' -f $names[$i],($rates['MMU+I'][$i]/$rates['I-Cache'][$i])) }
    }
    if ($Mode -eq 'All') {
        Write-Host 'Speedup MMU+I+D / MMU+I:'
        for ($i=0;$i -lt 4;$i++) { Write-Host ('{0,-16} {1:F2}x' -f $names[$i],($rates['MMU+I+D'][$i]/$rates['MMU+I'][$i])) }
    }
    Write-Host 'PASS: distinct RAM patterns and copies verified via NC access. SCTLR and translation registers restored. ACTLR.SMP remains set if explicitly enabled. No SD commands sent.'
} catch {
    Write-Warning "Benchmark interrupted: $_"
    throw
} finally {
    if ($script:restoreSafe) {
        try {
        if ($needTable) {
            Invoke-Fel @('write','0x47FFB000',$tableBackup) | Out-Host
            Invoke-Fel @('read','0x47FFB000','0x5000',$tableVerify) | Out-Host
            if ((Digest ([IO.File]::ReadAllBytes($tableVerify))) -ne (Digest $origTable)) { throw 'Translation table scratch restoration failed. Cold power-cycle.' }
            Write-Host 'Original table scratch restored and verified.'
        }
        } finally {
        Invoke-Fel @('write','0x2000',$backup) | Out-Host
        Invoke-Fel @('read','0x2000','0x2500',$verify) | Out-Host
        if ((Digest ([IO.File]::ReadAllBytes($verify))) -ne (Digest $orig)) { throw 'SRAM restore verification failed. Cold power-cycle.' }
        Write-Host 'Original SRAM restored and verified.'
        }
    } else {
        Write-Warning 'Native return not confirmed. No SRAM restore or automatic retry. Cold power-cycle before a new attempt.'
    }
    Write-Host "Last raw result: $result"
}
