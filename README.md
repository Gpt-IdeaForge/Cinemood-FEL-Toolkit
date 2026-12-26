# Cinemood FEL Toolkit

[Русский](README.ru.md) · [Application design / Концепция приложения](docs/application-design.md)

An independent, early-stage Windows recovery and diagnostics project for CINEMOOD IVI projectors with an Allwinner A33 SoC and internal microSD storage.

**Status:** documentation and hardware research. The graphical application, complete SD imaging/restoration and USB Mass Storage support are not available yet. The three FEL entry methods below have been tested on a CINEMOOD IVI with an Allwinner A33 and the PC_USER firmware; other board revisions and factory firmware have not been verified.

## What is FEL?

FEL is Allwinner's low-level USB service mode, implemented in the processor's built-in boot ROM. It can communicate with a computer before Android starts, including when a bootable storage device is missing. In FEL, a host can inspect memory, transfer code into RAM and execute it. FEL itself does not expose the internal microSD card as a Windows disk.

The target device identifies over USB as:

| Field | Value |
|---|---|
| Vendor ID (VID) | `1F3A` |
| Product ID (PID) | `EFE8` |
| Tested processor | Allwinner A33 (`soc=00001667`) |

The USB ID is shared by other Allwinner processors; it is not sufficient to identify a CINEMOOD board. Verify the processor and use only device-specific, tested operations.

## 1. Prepare the device and PC

- Use a charged projector, a known-good USB **data** cable and a direct USB port on the PC.
- Windows 10/11 x64 is the initial application target; driver instructions below are for Windows.
- Do not erase the card or change its partitions to enter FEL. Keep a backup of important data.
- Connect only the target device when testing. Stop any other flashing or diagnostic software.

## 2. Enter FEL

### Method A — Android Debug Bridge (ADB)

Use this if the running Android system provides ADB access. For manual diagnostics, obtain the Android SDK Platform-Tools from [Google](https://developer.android.com/tools/releases/platform-tools). In PowerShell, from the extracted Platform-Tools directory:

```powershell
.\adb.exe devices -l
```

Check that the intended CINEMOOD is listed as `device`. If it is `unauthorized`, authorize the computer on the device if possible. Do not bypass authorization. If more than one device appears, select the correct serial with `-s` or disconnect the others.

```powershell
.\adb.exe reboot efex
```

The device should disconnect from ADB and reappear as USB `1F3A:EFE8`. The `efex` reboot target is firmware-specific; it was verified on the PC_USER firmware. ADB is optional and is not required for FEL operations.

### Method B — physical buttons (without ADB or disassembly)

Tested on the CINEMOOD IVI described above, with a working bootable microSD:

1. Shut down the projector normally and disconnect USB.
2. Hold the **Right** navigation button; keep holding it.
3. Connect the USB data cable to the PC.
4. Switch on with Power.
5. While holding Right, press Power three short times (roughly half a second apart).
6. Wait briefly and release Right.

Check the USB device in Windows. The display and charging LED need not light up while in FEL. If it boots normally, shut it down and retry the sequence. Do not repeatedly hold Power for a forced shutdown.

### Method C — no bootable microSD (last resort)

On the tested CINEMOOD IVI, with the internal card removed, simply connecting the USB cable to the PC caused immediate FEL enumeration, without pressing any buttons.

This method requires access to the internal card and is intended for a device that is already open or needs hardware service. Fully shut the projector down, disconnect USB/external power and ensure the card slot is de-energized before removing or inserting a card. Do not hot-swap it, short pins or erase a working card to force FEL. If you have no safe access to the internal card, use method A or B.

## 3. Install the FEL USB driver (Windows)

If Windows shows an unknown USB device, first identify it:

1. Open **Device Manager** (Win+X → Device Manager).
2. Find the new device under Other devices or USB devices.
3. Open its Properties → Details → Hardware Ids. Look for `USB\VID_1F3A&PID_EFE8`. A longer instance path is normal.
4. If the ID is different, stop. Do not replace the driver of an unrelated device.

A PowerShell check (no changes to drivers):

```powershell
Get-PnpDevice -PresentOnly |
    Where-Object InstanceId -match '^USB\\VID_1F3A&PID_EFE8' |
    Format-Table Status, FriendlyName, InstanceId -AutoSize
```

If FEL is already accessible with a working WinUSB driver, skip installation. Otherwise use [Zadig](https://zadig.akeo.ie/), a USB driver setup utility:

1. Download Zadig from its official site and start it. Allow the Windows administrator prompt for driver installation if required.
2. Select **Options → List All Devices**.
3. Select only the FEL device. Its USB ID must be `1F3A EFE8`. The displayed name can vary.
4. Choose **WinUSB** as the new driver (not libusb-win32).
5. Click **Install Driver** or **Replace Driver** and wait for confirmation.
6. Close Zadig. If needed, disconnect/reconnect the cable and re-enter FEL.

**Do not install the FEL driver for ADB, a USB hub, your keyboard, a card reader or a different device.** Do not disable driver-signature enforcement or other security settings. ADB uses its own appropriate USB driver. Driver installation is a separate one-time Windows setup even for a portable application.

## 4. Verify FEL before continuing

The future GUI will verify USB access and the chip ID on its connection screen. Until it is available, a compatible Windows build of [sunxi-fel](https://github.com/linux-sunxi/sunxi-tools) can be used as an optional diagnostic tool. Obtain it from a trusted source or build the upstream source; this repository does not yet include it.

From its directory:

```powershell
.\sunxi-fel.exe -l
.\sunxi-fel.exe ver
```

Expected example (serial omitted):

```text
USB device 001:006   Allwinner A33 ...
AWUSBFEX soc=00001667(A33) ...
```

If the hardware ID exists but the tool cannot open it, check WinUSB, the data cable and whether another FEL application has exclusive access. If Windows reports a USB descriptor failure without the expected VID/PID, try a different data cable or direct USB port first. If ADB is still connected, the device has not entered FEL yet.

## Planned workflow

1. **Connection:** detect ADB, FEL (including a missing driver), disconnection and unsupported devices. Offer contextual instructions and relevant actions. Continue only after a supported FEL session is verified.
2. **Operations:** keep the device status visible, save/restore a raw SD image, optionally expose the card as USB Mass Storage and run battery diagnostics.

FEL will be the bootstrap/control channel; efficient imaging may temporarily use a verified RAM-loaded helper and USB Mass Storage instead of the BootROM protocol. No on-device software or Android installation will be required for recovery. The implementation and write safeguards must be tested before restoration is enabled.

### References

- [sunxi-tools / sunxi-fel manual](https://github.com/linux-sunxi/sunxi-tools/blob/master/sunxi-fel.1)
- [Zadig — official website](https://zadig.akeo.ie/)
- [Microsoft WinUSB documentation](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/winusb-installation)
- [Android SDK Platform-Tools](https://developer.android.com/tools/releases/platform-tools)

This is a community project, not affiliated with or endorsed by CINEMOOD, Allwinner or OpenAI. Original firmware images, personal backups and device identifiers are not distributed here.
