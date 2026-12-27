# Cinemood FEL Toolkit

[Русский оригинал](README.md) · [Application design](docs/application-design.md)

An independent diagnostic and recovery tool for CINEMOOD IVI projectors with an Allwinner A33 and internal microSD storage.

**Status: v0.3.5 preview.** The first wizard screen is implemented: USB detection, WinUSB verification and FEL version query. The second screen includes power monitoring, PMIC shutdown, A33 watchdog reboot and experimental SD card diagnostics. All three operations were confirmed by the user on a physical CINEMOOD IVI in v0.1.5. v0.1.6 introduces updated layout and the Windows system dialog font; the window is resizable. v0.2.0 moves monitoring and SD diagnostics to separate screens within one window. In v0.2.0 the user confirmed successful reading of all three test sectors on a physical CINEMOOD IVI with a working card. v0.2.1 fixes rendering of scrollable text fields. v0.2.2 adds extended SD information, boot0 checksum verification and read-speed measurement. v0.2.3 corrects timing and adds CRC32 verification of the first test sector. v0.3.0 adds experimental read-only USB Mass Storage; the user confirmed the disk and partitions appearing in Windows. v0.3.1 changes disk detection, return to FEL, and reading speed; the user reported unstable attachment in both Mass Storage versions. v0.3.2 adds diagnostic profiles, a Windows journal, and a native read test before switching USB; stability still requires physical testing. v0.3.3 extends SD diagnostics with Default Speed and High Speed modes up to 50 MHz, both bus widths, and CMD6/PLL verification; USB Mass Storage is unchanged. v0.3.4 fixes SCSI replies, BOT recovery and premature USB exit, and adds a volatile USB trace in SRAM; the primary SD profile is 24 MHz / 4 bits / CMD17. v0.3.5 changes the USB/SCSI vendor to Forge (the SCSI vendor field has eight characters); v0.3.4 behavior is unchanged. Stability still requires physical testing. The user also confirmed FEL entry with the stock SD card and original firmware. Built-in image backup and restore remain unavailable. ADB FEL entry is implemented directly through WinUSB or an already-running local ADB server. The reboot button is available whenever an ADB device is detected, without model or manufacturer checks. The command is sent after user confirmation; normal ADB authorization remains in effect.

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
- Run `Cinemood-FEL-Toolkit-v0.3.5-x64.exe` directly, without extraction. Go, .NET, Python, libusb, sunxi-fel and ADB are not required for FEL. The EXE is currently unsigned.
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

In v0.2.2, after the three test sectors are successfully read, CMD13, SCR and SD Status are read and card parameters and speed classes decoded. If an eGON.BT0 header is found at LBA 16, its additive checksum is checked (length 32 bytes to 256 KiB, divisible by four). This does not verify the entire boot chain. In v0.3.3, the CMD17 test starting at LBA 0 runs in Default Speed at 400 kHz (128 KiB), 12, 24 and 25 MHz (1 MiB each), with both 1-bit and 4-bit widths when CSD/SCR permit. After checking capabilities and confirming the CMD6 switch, High Speed is tested at 12, 24, 25 and 50 MHz in both supported widths. 25/50 MHz require confirmed PLL_PERIPH lock at 600 MHz; if the PLL is disabled but already configured for 600 MHz, it is enabled temporarily and restored after diagnostics. The PLL frequency is not retuned. Unsupported modes are skipped and further tests stop on error. Actual MMC2 registers and timing mode are logged for each measurement. Checksums of identical ranges are compared; each first-sector CRC32 is compared with the initial read. UHS 1.8 V, DDR and eMMC are not tested. Timing measures from FEL EXEC to verified completion, including USB overhead, reading and checksum calculation, but without transferring the full data array to the PC. Rates exceeding the physical bus limit are rejected. This estimates the speed of this read path, not USB image-copy throughput. There is no write benchmark. SD bus width changes temporarily until the next SD initialization; controller settings are restored on a healthy FEL session. The new modes were tested on a software model and still require physical testing.

Operations use the built-in FEL protocol, without launching PowerShell or sunxi-fel. A temporary ARM helper is loaded into SRAM for precise 32-bit access; original bytes are restored after successful diagnostics. Following a shutdown/reset command or protocol error, no further SRAM writes are attempted. Charging, voltage, nominal capacity, battery protection settings and SD contents are unchanged. Monitoring and other FEL operations cannot run concurrently; stop monitoring before shutting down or rebooting. Do not disconnect USB during operations or run other FEL tools. USB connection changes stop monitoring; reconnect the projector after a protocol error.

### USB Mass Storage (experimental, read only)

Enter FEL, click Next, USB Mass Storage, and Connect USB disk. The Read only checkbox is permanently checked and disabled. The application verifies A33, PMIC and SD reads, then loads a verified temporary helper into SRAM. FEL disappears and a standard Windows USB disk (USBSTOR) should appear. WinUSB is not needed for this mode. The entire card is exported, not just its FAT partition. USB BOT/SCSI reports WP=1 and DATA PROTECT on writes; the ARM code has no SD write or erase commands. In v0.3.4, first select profile **0 — SD 24 MHz / 4 bits / CMD17, USB Full Speed**. This is the verified SD Default Speed mode; profile 1 changes only USB to High Speed (with Full Speed fallback), profile 2 is a 12 MHz / 1-bit / USB Full Speed fallback. CMD18, 50 MHz and SD High Speed switching are not used in Mass Storage. Before handoff, the native CMD17 read checks CRC32 of LBA 0, 16 and 2048 against the basic probe. On mismatch, the disk does not start. The 64-bit READ CAPACITY(16) address is corrected, VPD 0x83 is supported, short BOT responses and reset recovery are changed, and USB waits are bounded. Effective USB throughput is not guaranteed. A PnP disk interface does not prove accessibility: check Disk Management.

Check the device in Disk Management. Do not accept initialization or formatting prompts. Windows may not assign a letter to an unsupported filesystem. When finished, safely eject the disk. The helper attempts to return to FEL after a successful SCSI eject or a disconnect event with invalid VBUS. USB reset, deconfiguration and suspend no longer trigger automatic exit. If FEL does not appear, reconnect the cable; if necessary, power off the projector and enter FEL manually. Leave the Mass Storage screen open until FEL returns: the application attempts to read a volatile SRAM ring (last 62 SETUP, CBW/CDB, CSW, USB IRQ, SD errors, BOT reset, timeouts and exit reason events), verifying the session serial. BROM or cold reset can erase the trace; if so, an additional USBPcap capture can reveal the Windows exchange. Copy the full application journal. No writes to the card are made.

**Private testing only:** this mode uses the non-unique test VID/PID [1209:0001](https://pid.codes/1209/0001/) with a random CFT session serial. Not intended for production or distributed devices. An allocated ID is required for a production USB device. SCSI code has been model-tested; physical USB enumeration is not yet confirmed.

Helper source: [firmware/msc](firmware/msc). CI compiles ARM code using arm-none-eabi-gcc and embeds it in the EXE; to build manually first run `bash firmware/msc/build.sh` in Linux/WSL with ARM GCC and binutils. Without a compiled helper, the operation refuses to start.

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
