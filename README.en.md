# Cinemood FEL Toolkit

[Русский оригинал](README.md) · [Application design](docs/application-design.md)

An independent diagnostic and recovery tool for CINEMOOD IVI projectors with an Allwinner A33 and internal microSD storage.

**Status: v0.4.4 preview (experimental 0.4.x branch based on v0.2.3).** The first wizard screen is implemented: USB detection, WinUSB verification and FEL version query. The second screen includes power monitoring, PMIC shutdown, A33 watchdog reboot and experimental SD card diagnostics. All three operations were confirmed by the user on a physical CINEMOOD IVI in v0.1.5. v0.1.6 introduces updated layout and the Windows system dialog font; the window is resizable. v0.2.0 moves monitoring and SD diagnostics to separate screens within one window. In v0.2.0 the user confirmed successful reading of all three test sectors on a physical CINEMOOD IVI with a working card. v0.2.1 fixes rendering of scrollable text fields. v0.2.2 adds extended SD information, boot0 checksum verification and read-speed measurement. v0.2.3 corrects timing and adds CRC32 verification of the first test sector. SD image backup and restoration remain unavailable. A separate USB Mass Storage test with a 16 MiB virtual read-only disk is included; SD access through USB is not implemented yet. ADB FEL entry is implemented directly through WinUSB or an already-running local ADB server. The reboot button is available whenever an ADB device is detected, without model or manufacturer checks. The command is sent after user confirmation; normal ADB authorization remains in effect.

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

- Windows 10/11 x64; a working USB data cable; a sufficiently charged projector.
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

1. Shut down the projector normally and disconnect USB.
2. Press and hold the **Right** navigation button.
3. Connect the USB cable to the PC.
4. Switch on using Power.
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
- Run `Cinemood-FEL-Toolkit-v0.4.4-x64.exe` directly, without extraction. Go, .NET, Python, libusb, sunxi-fel and ADB are not required for FEL. The EXE is currently unsigned.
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

In v0.2.2, after the three test sectors are successfully read, CMD13, SCR and SD Status are read and card parameters and speed classes decoded. If an eGON.BT0 header is found at LBA 16, its additive checksum is checked (length 32 bytes to 256 KiB, divisible by four). This does not verify the entire boot chain. Sequential CMD17 reads starting at LBA 0 are tested at 400 kHz (128 KiB), then at 12 and 24 MHz (1 MiB each) if allowed by CSD; when SCR advertises support, the faster modes use a 4-bit bus. Sums of identical ranges are compared; the CRC32 of the first sector of each test is checked against the initial read. Timing measures from FEL EXEC to verified completion, including USB overhead, reading and checksum calculation, but without transferring the full data array to the PC. Rates exceeding the physical bus limit are rejected. This estimates the speed of this read path, not USB image-copy throughput. There is no write benchmark. SD bus width changes temporarily until the next SD initialization; controller settings are restored on a healthy FEL session. The new modes were tested on a software model and still require physical testing.

Operations use the built-in FEL protocol, without launching PowerShell or sunxi-fel. A temporary ARM helper is loaded into SRAM for precise 32-bit access; original bytes are restored after successful diagnostics. Following a shutdown/reset command or protocol error, no further SRAM writes are attempted. Charging, voltage, nominal capacity, battery protection settings and SD contents are unchanged. Monitoring and other FEL operations cannot run concurrently; stop monitoring before shutting down or rebooting. Do not disconnect USB during operations or run other FEL tools. USB connection changes stop monitoring; reconnect the projector after a protocol error.

## 6. Build from source

Go 1.24 or newer is required only by developers. The application uses the Go standard library, system Win32/WinUSB APIs and its own FEL version-query implementation.

```powershell
go test ./...
go vet ./...
$env:CGO_ENABLED = "0"
$version = (Get-Content internal/buildinfo/version.txt -Raw).Trim()
go build -trimpath -ldflags="-s -w -H=windowsgui" -o "Cinemood-FEL-Toolkit-v$version-x64.exe" ./cmd/toolkit
```

These commands target Windows x64. Protocol tests use simulated USB, so they do not replace testing on a physical projector.

## 7. What's next

- Power management was confirmed on the projector; the next stage is SD diagnostics in FEL.
- SD diagnostics: initialization, CID/CSD, capacity and read-only test sectors.
- SD image backup with progress, error handling and SHA-256.
- Guarded image restoration after verifying backup on a spare card.
- USB Mass Storage (read-only first) and extended battery diagnostics.

FEL is the initial control channel. Fast SD access will require verified RAM code or another verified transport. Image writing will only be enabled after testing and implementation of safeguards.

## References

- [FEL USB protocol](https://github.com/hno/Allwinner-Info/blob/master/FEL-usb/USB-protocol.txt)
- [sunxi-tools](https://github.com/linux-sunxi/sunxi-tools)
- [Microsoft WinUSB](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/winusb-installation)
- [Zadig](https://zadig.akeo.ie/)
- [Android SDK Platform-Tools](https://developer.android.com/tools/releases/platform-tools)

This is a community project, not an official product of CINEMOOD, Allwinner or OpenAI. Factory images, personal backups and device identifiers are not distributed.


### USB Mass Storage — virtual disk (0.4.x branch)

On the operations screen choose “USB Mass Storage test”, then “Start USB test”. The test runs in A33 SRAM and uses USB0 and the KEYADC button controller; RTC and watchdog are used on return. It does not access the PMIC, SD or MMC controller. USB Full Speed, one removable SCSI LUN with a virtual capacity of 16 MiB (32,768 sectors of 512 bytes). Sectors are generated on the fly without allocating that amount of memory: all zeros except text verification markers at LBA 16 and the last LBA. There is no MBR, partition table or file system. All write commands are rejected with DATA PROTECT / WRITE PROTECTED. 1209:0001 is the shared private-testing PID, and the C4T serial is generated per session.

Check Disk Management (diskmgmt.msc) and Device Manager. A 16 MiB disk without partitions is expected, possibly with “Not Initialized” status. USBSTOR in the program only confirms the USB device, not capacity. No drive letter is expected. Do not initialize or format the disk or install Zadig for MSC. Finish reading before returning to FEL; keep the device connected for at least 2 minutes to test stability. No real medium contents are used.

In v0.4.0 the user confirmed error-free Windows disk device enumeration. In v0.4.1 the identity is fixed: USB manufacturer IdeaForge, USB product IdeaForge USB Disk, SCSI vendor Idea and product Forge USB Disk (expected Windows name: Idea Forge USB Disk USB Device). The name does not depend on medium presence or future write mode.

In v0.4.2 the user confirmed two successful Mass Storage → FEL cycles and a stable connection. In v0.4.3 the Right-key threshold was reduced from 751 to 451 fresh KEYADC samples: on the tested projector this should reduce actual hold time from about 5 to about 3 seconds, but measurement is still needed. The KEYADC value for Right is 0x29 and idle is 0x3F; release or another key cancels the count. If RTC GP2 is free (0) or already contains FEL flag 0x5AA5A55A, the program verifies that flag, completes the active BOT exchange if possible, disconnects USB and reboots the A33 with the watchdog. An unrelated flag is not overwritten. If unsuccessful, power off and enter FEL manually. Forced exit on a stuck BOT exchange is only safe with the immutable test disk; future write mode requires separate safe completion. In v0.4.3 Windows did not discover the disk, USB later reported descriptor failure (Code 43), and the Right key stopped responding. v0.4.4 disables ARM unaligned memory accesses and parses USB/SCSI packet fields byte by byte. This is a hypothesis pending hardware verification. The virtual disk, USB speed and key threshold are unchanged. Next stages after stable operation: virtual FAT12 file system, read-only SD access and optimization. The main branch remains unchanged.
