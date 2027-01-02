# Cinemood FEL Toolkit

[Русский оригинал](README.md) · [Application design](docs/application-design.md)

An independent diagnostic and recovery tool for CINEMOOD IVI projectors with an Allwinner A33 and internal microSD storage.

**Status: v0.8.1 preview.** Experimental USB Mass Storage for SD (read-only by default; writes require confirmation) and RAM disk. v0.6.1 diagnostics confirmed 24.08–24.09 MB/s on the 32 GB card with full byte comparison and controller recovery. v0.5.5 tested on CINEMOOD IVI: USB Bulk DMA IN 47.12 and DMA OUT with verification 28.15 MB/s; RAM Mass Storage 43.19 MB/s read, 40.87 MB/s write (CrystalDiskMark), formatting, three 128 MiB cycles with matching SHA-256 and intact initial files. The 32 GB card reached 23.42 MB/s reading via USB Image Tool. On v0.7.1 the user restored an entire 32 GB card and booted its original firmware (about 12 MB/s; no whole-card hash comparison). Built-in image creation/restoration is not yet available.

**New in v0.8.1:** stable mode-specific USB serials based on read-only A33 SID, independent random session cookie and random RAM test seed. Invalid/unavailable SID falls back to a random serial. New USB REV 0801; VID/PID, device names, buffers and read/write paths unchanged. Hardware acceptance pending.

**New in v0.7.6:** common Read-only checkbox above both medium selectors, shorter RAM connection dialog and SD description, explicit 3-second Right-button guidance, FAT32 label Idea Forge and USB Mass Storage naming without duplicate USB in the SCSI product. No changes to SD/RAM data paths, clocks, buffer sizes, VID/PID, protocol revision or per-session serial generation.

**New in v0.7.5:** final stabilization candidate: default 864 MiB RAM disk (1 GiB DRAM, 128 MiB lower and 32 MiB upper reserve); previous 128/256/512 MiB sizes retained. New layout, centered LED legend, simplified eject dialogs, ADB reboot with an unconfirmed-operation warning, immediate first battery sample, and Bulk return confirmation. The new RAM size needs physical validation; SD algorithms and buffer sizes are unchanged. The rebuilt SD ARM payload is byte-identical to 0.7.4 (SHA-256: 9c3407ebfc7b745374cf624a8ff94f5f3e0c2d370416fa5c640459a02281ce38).

**New in v0.7.4:** adaptive dual 1 MiB SD read banks and dual 4 MiB write-back banks, explicit read-only disk exit fix, recovery-aware ADB discovery and activity-driven RGB LED legend. Clocks and USB DMA chunks are unchanged. Hardware tests on v0.7.4 confirmed explicit FEL return from all four RAM/SD RO/RW modes, RAM sequential 43.54/40.62 MB/s and a matching SHA-256 for a 1 GiB SD image; SD reading 23.13 MB/s, SD writing 14.24 MB/s (32 GB card, partial 1 GiB run). The Android reference on that card yielded 12.0/10.4 MiB/s writes at 4/16 MiB. Whole-card readback and the new maximum RAM size still require validation.

**New in v0.6.5:** a separate direct BootROM FEL startup profile (no card or damaged bootloader). After power checks and an exact match of 12 CCU registers, the toolkit enables the 600 MHz PLL Peripheral, DMA and MBUS with lock/readback checks, then uses the existing DRAM helper. Unknown or intermediate profiles are refused. Previously tested cold and warm profiles are retained. The new sequence requires testing on the physical projector; SD write algorithms from v0.6.4 are unchanged.

**New in v0.7.2:** FEL/MSC/Bulk transitions, session serial and USB location validation, distinct USBSTOR/disk/ejected/unconfirmed states, retry after a verified SD failure recovery. Incomplete FEL operations remain blocked across Toolkit restarts (recovery.pending under %APPDATA%\Cinemood-FEL-Toolkit). If recovery is unconfirmed, finish all disk activity. ADB reboot remains available after confirmation; recovery is cleared only after a supported FEL response from the matching USB attachment, or explicit identification if the port cannot be matched. Otherwise perform a cold restart and confirm it. A second Toolkit instance in the same Windows session is blocked. ARM payloads, DMA, clocks, buffer sizes and data paths are unchanged. Automatic eject → FEL is still not guaranteed.

**In v0.7.1:** first stabilization release. SD shutdown succeeds only after accepted writes drain without errors; a failed/uncertain card or USB DMA stop cannot cause a successful return to FEL. SCSI error status on a failed SD eject or malformed no-data commands; MSC host wait increased to 30 seconds, independent of SD bank backpressure. No new diagnostic counters. Existing RAM, SD and Bulk data paths and bank sizes are retained. Windows safe removal still does not guarantee a return to FEL. Hardware validation pending. See [roadmap](ROADMAP.md) and [changelog](CHANGELOG.md).

## 1. What is FEL?

FEL is Allwinner's USB service mode, implemented in the processor's built-in BootROM. It enables communication with a PC before Android starts, including without a bootable card. FEL allows reading memory, loading and executing code in RAM, but does not itself expose microSD as a USB disk.

| Field | Value |
|---|---|
| USB VID | `1F3A` |
| USB PID | `EFE8` |
| Target processor | Allwinner A33 (`0x1667`) |
| Protocol version | FEL 1 |

The USB ID is shared by other Allwinner processors. Successful A33 verification does not establish the CINEMOOD board model. SD diagnostics are intended only for the documented CINEMOOD IVI board; do not run them on other A33 devices.

## 2. Preparation

- Windows 10/11 x64; a working USB data cable.
- **Recommended battery charge: at least 30%. Using Toolkit with a low battery is not recommended.** Charge the projector and ensure reliable power before operations, particularly lengthy SD reads or writes. Successful FEL entry with a fully discharged battery does not guarantee stable subsequent operations.
- Connect only one FEL device and close other flashing utilities.
- Back up important data. Do not erase or format the card to enter FEL.

## 3. How to enter FEL

The following three methods were tested on a CINEMOOD IVI with Allwinner A33 and PC_USER firmware. Other revisions and firmware have not been verified.

### A. Via ADB

If Android boots and authorized ADB is available, use [Android SDK Platform-Tools](https://developer.android.com/tools/releases/platform-tools). In PowerShell from the Platform-Tools directory:

```powershell
.\adb.exe devices -l
```

Ensure that the intended projector is connected and its status is `device`. If `unauthorized`, authorize access on the device; do not bypass authorization. If multiple devices are connected, select the intended one with `-s` or disconnect the others.

```powershell
.\adb.exe reboot efex
```

The `efex` command is firmware-specific. Expect USB ID `1F3A:EFE8` afterward. ADB is an optional way to enter FEL, not a Toolkit dependency.

### B. Physical buttons (without ADB or disassembly)

On the tested projector, entering FEL using the buttons works reliably with a normal battery charge and with a fully discharged battery. Entry may be unreliable with a low but nonzero charge. Charging the battery before using Toolkit is recommended.

1. If the projector is still on, prefer a normal shutdown. If this does not work, force a hardware shutdown by holding the Power button for **at least 30 seconds**. If possible, wait for data writes to finish first. Disconnect USB.
2. Press and hold the **Right** navigation button.
3. Connect the USB cable to the PC. If the battery is fully discharged, wait 0.5–1 second while continuing to hold Right.
4. Press Power once.
5. While holding Right, briefly press Power three times (roughly 0.5 seconds apart).
6. Wait and release Right.

The display and charging LED may remain off in FEL. If Android boots normally, shut down the projector and repeat the sequence.

### C. Without an SD card (last resort)

On the tested projector without an internal microSD, simply connecting USB from the PC enters FEL, without pressing buttons.

This method is suitable for a device that is already open for service. Before removing or inserting the card, fully shut down the projector, disconnect external power and ensure the slot is de-energized. Do not hot-swap the card, short contacts or erase a working card's bootloader. If the card slot cannot be accessed safely, use A or B.

## 4. Install the FEL driver in Windows

If WinUSB already works with FEL, skip this section.

1. Open **Device Manager** (Win+X).
2. Find the new USB device → Properties → Details → Hardware Ids.
3. Verify the exact ID: `USB\VID_1F3A&PID_EFE8`. If it differs, do not replace the driver.
4. Download and run [Zadig](https://zadig.akeo.ie/). Approve the administrator prompt if needed.
5. Enable **Options → List All Devices**.
6. Select ONLY the device with USB ID **1F3A:EFE8** (the name may vary).
7. Choose **WinUSB** as the new driver, click Install Driver / Replace Driver and wait for completion.
8. Close Zadig; reconnect USB and enter FEL again if needed.

Do not replace ADB, hub, keyboard or card reader drivers. Do not disable driver-signature enforcement. Zadig is needed only to install the driver, not every time the application runs.

## 5. First launch

- Download the versioned Windows x64 EXE from [Releases](https://github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/releases). A SHA-256 checksum is published alongside it.
- Run `Cinemood-FEL-Toolkit-v0.8.1-x64.exe` directly, without extraction. Go, .NET, Python, libusb, sunxi-fel and ADB are not required for FEL. The EXE is currently unsigned. Windows 10 or 11 x64 is required; Windows 7/8 are unsupported by the current Go 1.24 build.
- The first screen automatically checks USB; the En / Ru switch changes language without restarting. The status appears at the top, with relevant recommendations below. Guide and Zadig links are clickable, with no manual check button.
- Possible states: device not connected; ADB connected, without a working driver, authorization required or offline; unidentified USB device with a problem; FEL without WinUSB; FEL with driver but no response; multiple FEL devices; unsupported processor; verified A33 FEL. USB identification does not confirm the projector model. For an unidentified device, check the hardware IDs; do not install WinUSB on arbitrary devices.
- If FEL responds, the application displays USB ID, driver, SoC, protocol version and scratchpad. Next is enabled only after successful A33 verification. When ADB is connected, the Reboot into FEL button is shown. The application uses an already-authorized local ADB server or its own USB ADB transport with a working WinUSB driver. With a direct connection, Android may request authorization of a new key: approve it on the projector. The Toolkit key is created only when authorization is requested and stored in the user's Cinemood-FEL-Toolkit configuration directory; adb.exe keys are not read. The button is enabled in all detected ADB states, including offline, missing authorization and driver errors; connection errors are shown when the command is attempted. With several devices, choose the intended target in the dialog. The `efex` command is firmware-specific, so select your projector. The IdeaForge and ChatGPT logos open their respective websites.
- The second screen contains a menu of four operations (see below). Monitoring and diagnostics have separate screens with journals. The version query does not read or write memory or the SD card.

If verification fails, close other FEL tools and check the driver, cable and USB port. Once a WinUSB open error is resolved, verification continues automatically. After a transaction error, the application does not repeat the FEL command until reconnection; USB status continues to update automatically.

### Power management in FEL

Connect the CINEMOOD IVI with A33, close other FEL tools, wait for the green FEL status and click Next.

- **Power monitoring** — equivalent to `Start-Monitor.cmd`: battery voltage, charge/discharge currents, charging status, SOC and PMIC gauge-valid flag. The first reading follows initialization, then every 30 seconds after the previous reading completes. If capacity is not configured, SOC is an estimate. Monitoring opens on a separate screen and starts immediately. Click Stop monitoring, then Back to select another tool. The last 2,000 readings are available in a scrollable, copyable log.
- **Power off** — equivalent to `Start-PowerOff.cmd`: verify PMIC ID 0x06 and set only bit 7 of register 0x32 (preserve the remaining bits). Confirmation is required. USB may disappear or reappear in FEL if external power is supplied. This is not a guarantee of complete power removal.
- **Restart** — equivalent to `sunxi-fel wdreset` on A33. A watchdog reset, not a cold power cycle. Confirmation is required; the projector may boot Android or return to FEL.

### SD card diagnostics (experimental)

Select SD card diagnostics and Start test. The expected DCDC1 configuration (3.0 V, not a physical measurement), initial MMC2 state and PC pins are checked. Temporary ARM code initializes SDHC/SDXC at 400 kHz in 1-bit mode, obtains CID/CSD and reads three sectors: LBA 0, 16, 2048. The journal includes CMD/ACMD status, OCR, capacity, byte count and CRC32 of each completed sector. Further reads stop on error. Only cards with CSD v2 are accepted. This is a sample check, not a full-media or filesystem check. An error does not prove a physical card failure. The program sends no write or erase commands, does not alter PMIC voltage and restores SRAM and MMC2 CCU/GPIO settings on a healthy FEL session. Reconnect after uncertain execution or protocol errors. The ARM code was checked using a software model; the user successfully read all three sectors on a physical CINEMOOD IVI in v0.2.0.

CMD13, SCR and SD Status are also read, card parameters decoded, and the additive boot0 eGON.BT0 checksum checked if its length is valid. v0.6.1 uses the tested DRAM initialization, followed by a short CMD17 PIO reference (128 KiB, 24 MHz, 4-bit) compared against CMD18 IDMA. This is a correctness check, not a separate speed test. CMD6 queries and enables SD High Speed; when confirmed, only fixed sample phase 3 and output phase 3 are tested at 50 MHz (CCU 0x8130030B), which passed the short v0.6.0 test on both 32 and 128 GB cards. After a successful comparison, two 16 MiB reads are performed (CMD18, 1 MiB chunks, LBA 0). Every byte of the two independent buffers, the reference, guard regions and sample-sector CRC32 values are compared; native timing (24 MHz timer) excludes USB and subsequent verification. The nominal limit for 50 MHz / 4-bit is 25 MB/s; actual throughput is lower. On any error, no read retry or phase scan is performed. Once DMA/FIFO shutdown is confirmed, the controller returns to 24 MHz before CMD13/CMD12; card readiness is checked again. If recovery is not confirmed, reconnect. The log shows completed bytes for each pass, failed chunk LBA and separate recovery results. UHS 1.8 V, DDR and clocks beyond 50 MHz are not used; PMIC voltages are unchanged, there are no write or erase commands. Source: `firmware/sdidma/`. Two 32 GB card passes (24.08/24.09 MB/s) and normal restoration were confirmed on physical hardware in v0.6.1; sustained reads on the 128 GB card and recovery after errors remain unverified.

Operations use the built-in FEL protocol, without launching PowerShell or sunxi-fel. A temporary ARM helper is loaded into SRAM for precise 32-bit access; original bytes are restored after successful diagnostics. Following a shutdown/reset command or protocol error, no further SRAM writes are attempted. Charging, voltage, nominal capacity, battery protection settings and SD contents are unchanged. Monitoring and other FEL operations cannot run concurrently; stop monitoring before shutting down or rebooting. Do not disconnect USB during operations or run other FEL tools. USB connection changes stop monitoring; reconnect the projector after a protocol error.

## 6. Build from source

Go 1.24 or newer is required only by developers. The application uses the Go standard library, system Win32/WinUSB APIs and its own FEL version-query implementation.

Before building, regenerate native helpers from the same commit using the ARM cross-compiler on Linux/WSL (as CI does): `bash firmware/usbtest/build.sh`, `bash firmware/usbbulk/build.sh`, `bash firmware/sdidma/build.sh`. Do not embed stale payloads from other versions.

```powershell
go test ./...
go vet ./...
$env:CGO_ENABLED = "0"
$version = (Get-Content internal/buildinfo/version.txt -Raw).Trim()
go build -trimpath -ldflags="-s -w -H=windowsgui" -o "Cinemood-FEL-Toolkit-v$version-x64.exe" ./cmd/toolkit
```

These commands target Windows x64. Protocol tests use simulated USB, so they do not replace testing on a physical projector.

## 7. What's next

See [ROADMAP.md](ROADMAP.md) for the stabilization checklist and planned 0.8.x features.

## References

- [FEL USB protocol](https://github.com/hno/Allwinner-Info/blob/master/FEL-usb/USB-protocol.txt)
- [sunxi-tools](https://github.com/linux-sunxi/sunxi-tools)
- [Microsoft WinUSB](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/winusb-installation)
- [Zadig](https://zadig.akeo.ie/)
- [Android SDK Platform-Tools](https://developer.android.com/tools/releases/platform-tools)

This is a community project, not an official product of CINEMOOD, Allwinner or OpenAI. Factory images, personal backups and device identifiers are not distributed.


### USB Mass Storage — RAM disk

On the operations screen choose “USB Mass Storage”. RAM disk sizes of 128, 256, 512 and 864 MiB (864 MiB default; 512-byte sectors) are available. RAM disk is selected by default; SD card can be selected (see below). The common Read-only checkbox sits above both selectors. “Read-only” is checked by default; unchecking it enables experimental writes to the RAM disk only. “Populate with data” is checked by default: it creates an MBR with FAT32, the Idea Forge label, README.txt, a DOCS folder, benchmark.bin (32 MiB), and largefile.bin (half the full disk capacity). Both large files are filled with pseudorandom data. If unchecked, the entire disk is zeroed. Its contents are lost on every return to FEL.

On CINEMOOD IVI with A33 and 1 GiB DDR3L, the tested experimental DRAM initialization and MMU/I-cache/D-cache mode with ACTLR.SMP are used. Register profiles, DCDC5 configuration (1.35 V; not a physical measurement), RTC and memory samples for the selected size are checked. The application does not change voltages or issue SD/MMC commands. The ARM module in SRAM creates the disk directly in DRAM. USB 2.0 High Speed (with Full Speed fallback) and 32-bit FIFO transfers are used; negotiated USB speed and actual throughput must be checked separately. In read-only mode write commands are rejected with DATA PROTECT / WRITE PROTECTED; in write mode only WRITE(6/10/12/16) are accepted with direction, exact length and LBA range validation.

The USB product is Idea Forge USB Disk; SCSI Vendor is Idea and Product is Forge Disk. Windows normally displays Idea Forge Disk USB Device. 1209:0001 is the shared private-testing PID, and the C4T serial is derived from the SID and medium mode (random fallback if SID is unavailable). USBSTOR confirms USB device detection; v0.7.2 separately checks the active descendant Windows disk interface. This is not a capacity or filesystem check; a volume letter is not required. The disk is recognized after relaunching the application; Next is available only with verified FEL. Check Explorer and Disk Management. Formatting is allowed only for a positively identified writable RAM disk; do not modify other disks or install Zadig for MSC.

Safe removal and moving between computers: finish disk operations, use Windows/Linux normal safe removal and unplug. The projector stays in MSC while powered; its USB serial and RAM contents are retained when attached to a different PC. Abrupt disconnect can lose an incomplete command or unflushed OS cache. Ordinary suspend is not eject.

Return to FEL: finish operations, click Toolkit Eject and return to FEL. The application verifies the exact disk, locks its volumes, flushes caches, dismounts volumes and sends a session-specific SCSI command. Windows requires administrative privileges for direct disk and volume access. Toolkit requests UAC only for the explicit exit operation when needed; running the entire application as administrator is not required. Busy/uncertain operations are not forced. For a disk confirmed read-only by Windows IOCTL_DISK_IS_WRITABLE, unnecessary volume and disk flushes are skipped while locking, dismounting, identity checks and session-specific exit remain mandatory. Unknown media status is not treated as read-only. This fixes the 0.7.3 write-protected error in code; test on your Windows system. Alternatively, use normal safe removal and hold Right for about 3 seconds. RAM is lost on FEL/reset/power loss. Older MSC firmware does not support Toolkit explicit exit.

For the initial v0.5.5 check, first run USB Bulk Benchmark and confirm all DMA OUT passes succeed. Then connect a populated 512 MiB writable RAM disk. Copy a small test file from the PC to the disk and back, compare SHA-256; in CrystalDiskMark select the RAM disk and a 64 MiB test size, not 1 GiB. Do not store your only copy of valuable files in RAM. After read/write checks test stability and return to FEL. Tested DRAM module source is in firmware/dramtest, V3 is in experiment/dram.


#### USB High Speed: double FIFO and DMA IN/OUT (v0.5.5)

Double FIFO and DMA are enabled automatically, without switches. With USB High Speed, aligned blocks of at least 4 KiB use the A33 USB controller’s internal DMA (channel 0, EP1 IN or EP2 OUT, mode 1), in chunks up to 128 KiB. Cache contents are cleaned to DRAM before the first transfer. A writable RAM disk uses a non-cacheable DRAM region after initialization so CPU and DMA see the same contents. Short responses, tails and Full Speed use PIO; Full Speed uses single FIFO. On a DMA error, a partially transferred command is not replayed through PIO; BOT recovery or FEL re-entry is required. Safe eject is unchanged.

The journal shows expected SHA-256 hashes of the initial benchmark.bin and largefile.bin, independently computed on the PC from the current RAM disk seed. Copy them to the PC and compare hashes with PowerShell `Get-FileHash .\largefile.bin` (similarly for benchmark.bin). To measure speed, copy without Windows caching, for example `robocopy D:\ C:\Temp\CinemoodDMA largefile.bin /J /R:0 /W:0` (replace the drive letter and destination folder). v0.5.5 DMA IN/OUT and RAM disk writes were tested on the physical projector with matching SHA-256. On error, return to FEL via Right after finishing disk activity. v0.5.5 remains available for rollback.

The implementation is based on the register layout and internal DMA sequence in the [Allwinner SUN8IW5 driver](https://github.com/allwinner-zh/linux-3.4-sunxi/blob/master/drivers/usb/sunxi_usb/udc/sunxi_udc_dma.c).


### LED indication

Open LED indication on the mode-selection page. Enabled by default on Toolkit startup; applies to the next USB Mass Storage launch. Uncheck to disable indication. This does not affect USB Bulk or stock firmware.

| Color | State |
|---|---|
| Blue | SD Mass Storage idle |
| White | RAM Mass Storage idle |
| Green (active) | Reading |
| Red (active) | Writing, including draining pending writes |
| Purple | Cable disconnected, USB Mass Storage retained |
| Yellow | Critical failure |
| Off | FEL or indication disabled |

LEDs show actual activity without artificial blinking or hold delays; GPIO is written only on color changes. Priority: fault > write/drain > detached > read > idle. If VBUS detection is unavailable, physical cable loss may not be detected.

### USB Mass Storage — SD card (experimental)

Select “SD card” in USB Mass Storage. “Read-only” is enabled by default, RAM disk size and population controls are disabled. Before connection, power settings are checked without voltage changes, DRAM, CID/CSD, LBA 0/16/2048, High Speed support, and a short 128 KiB CMD18 IDMA read at 50 MHz / 4-bit, phases 3/3, fully compared against the PIO reference. On error the disk is not connected; reconnect the projector and do not automatically repeat failed operations.

A separate ARM module verifies the MMC2 profile, rereads LBA0 and compares CRC32 before enabling USB. It exposes the entire physical disk with its original 512-byte sectors and real capacity. Windows may show several partitions, including RAW/ext4; **do not format, initialize or repair** them. RO sets the WP flag, rejects SCSI write commands, and blocks SD write command dispatch. Erase/UNMAP commands are unsupported in both modes. Two independent non-cacheable 1 MiB buffers allow overlapping CMD18 IDMA with USB DMA IN. A small request keeps the tested 128 KiB read-ahead; larger requests may use up to 1 MiB. On read error, the disk does not substitute zeros: it sends a SCSI error with the remaining untransferred byte count, and further reads are blocked until returning to FEL. Ejection and FEL return work as for the RAM disk; do not remove the card while the projector is running.

First use a backed-up card. Check the correct capacity and read-only status in Disk Management, compare sectors LBA 0/16/2048 with the log and backup image. To measure speed, run `Cinemood-ReadBenchmark.ps1` in Volume mode on an existing partition (read-only); do not use write benchmarks. In v0.6.2 reading the 32 GB card reached 23.42 MB/s; sustained reading and the complete image hash still need separate confirmation.

#### Double-buffered SD writes

For experimental writes, clear “Read-only” and confirm that a verified backup exists. A CSD permanent/temporary write-protection flag blocks RW launch. Windows and background programs may modify the card immediately after connection. Do not test writes on the only copy of your firmware.

Windows may automatically write to SD, including creating or modifying System Volume Information. The toolkit does not check or modify Windows settings; use RO to prevent writes.

SD RW accepts only SCSI WRITE(6/10/12/16) validated for range and length. Write-back caching (WCE=1) uses two 4 MiB non-cacheable DRAM banks (up to 128 IDMA descriptors of 32 KiB each). USB DMA OUT/PIO fills one bank while MMC2 IDMA writes the other with CMD24/25. Adjacent LBAs are coalesced; partial banks are flushed after 5 ms idle, a non-contiguous write, or when full. Ordinary WRITE is acknowledged after full reception into RAM, without waiting for SD; sudden power loss may lose acknowledged data. FUA, SYNCHRONIZE CACHE, reads after writes, and explicit eject wait for all accepted writes and CMD13 TRAN/READY. The SD write transfer and programming share a 30-second budget; USB inactivity remains 30 seconds, and final drain has its own 30-second budget. On error further SD operations are blocked; writes are not retried automatically. On FEL return the firmware attempts to finish accepted writes; unconfirmed programming blocks watchdog reset. System eject retains MSC; explicit FEL exit requires hardware validation. Physical write performance and integrity of the new version need testing.

For the first test use a test card, copy a small file to an accessible FAT partition, eject, reconnect RO, read the file and compare SHA-256. Verify small operations first, then sustained sequential read/write; do not restore a full image until integrity has been checked.

### USB Bulk Benchmark (v0.5.5)

A separate dashboard tool, without SD, SCSI, a RAM disk or USBSTOR. The temporary ARM module uses the same verified DRAM initialization, a 128 KiB immutable pattern, a separate 128 KiB receive buffer and its own WinUSB interface. High Speed always uses double FIFO; Full Speed uses single FIFO. Connect the interface and then run PIO and DMA measurements. USB ID 1209:0002 is **for private laboratory testing only**, not for distributed devices; the PID is not unique. If Windows does not install WinUSB automatically, use Zadig only for Cinemood USB Bulk (1209:0002); do not change the FEL or MSC drivers.

At High Speed each pass reads/transfers 32 MiB, at Full Speed 4 MiB. Requests are 4/64/1024 KiB for IN and DMA OUT, 64/1024 KiB for PIO OUT. DMA IN/OUT are skipped at FS. DMA OUT verifies every received word against a unique pattern based on absolute offset and checks guard regions around the buffer. The report includes host transfer time, native time with verification, PIO/DMA bytes and the number of DMA transactions. Only a complete match of pattern and counters passes. On error the test stops; return to FEL. “Return to FEL”, holding Right and physically unplugging the cable use the verified RTC/watchdog mechanism. In v0.5.3 double FIFO was verified on the projector: 33.45 MB/s PIO IN, 47.62 MB/s DMA IN and 15.56 MB/s verified PIO OUT. DMA OUT requires hardware testing. Do not publish the test build as a stable release.

If a previous FEL operation is unconfirmed, Toolkit continues read-only ADB/USB discovery but blocks new commands. Follow the cold-restart instructions, enter FEL with the physical buttons, and confirm the restart; the persistent recovery marker is not removed merely because Android is detected.
