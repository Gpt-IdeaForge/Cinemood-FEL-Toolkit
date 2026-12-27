# Experimental A33 SRAM USB MSC / Экспериментальный USB-накопитель

Private testing only. Test VID/PID 1209:0001 is not unique. Do not use it for production or redistributed devices: https://pid.codes/1209/0001/.

The host validates the card using the existing SDHC/SDXC probe, reads SCR, selects the requested profile (compatibility up to 12 MHz and 1 bit; fast SD up to 24 MHz and 4 bits in default-speed mode), checks first-sector CRC32, stages a verified image in 0x2000..0x4fff and config and bounded preflight result in 0x5000..0x505f, and hands control to the gadget. BootROM stack region starts at 0x5c00; the gadget uses its own stack at 0x5b00. USB Full Speed or High Speed with Full Speed fallback, byte-wide FIFO PIO, BOT, one LUN; no writable export. SCSI sends DATA PROTECT for media-changing commands, advertises WP in MODE SENSE, and only exposes fixed CMD17/CMD18 read commands (auto-CMD12 for multi-block). Before USB takeover, the same native reader runs a bounded CMD17 or CMD17/CMD18 test and checks CRC32 against the verified initial sector; CMD18 also compares CRC32 for eight single-sector reads and one multi-sector read. SRAM is restored after the test. A failed SD command stops further reads until a new session. On eject (after CSW), USB deconfiguration, disconnect or sustained suspend the helper detaches USB, restores saved MMC2 CCU/GPIO state, resets USB0 and jumps to the normal FEL BootROM entry. This is experimental; host port disable may require replugging and manual FEL entry may still be necessary. Long selective suspend can cause exit. No DRAM, NAND, SD writes or persistent system settings are required. No CMD6 speed-mode switching or 50 MHz clock is attempted; 24 MHz is the previously validated SD clock.

Sources of register definitions and protocol:
- https://github.com/torvalds/linux/blob/master/drivers/usb/musb/sunxi.c (A33 controller register map)
- https://sources.debian.org/src/sunxi-tools/1.4.2%2Bgit20240825.4390ca-1/soc_info.c/ (A33 SRAM reserved regions)
- https://github.com/linux-sunxi/sunxi-tools/issues/111 (FEL re-entry and clean peripheral state)
- https://github.com/torvalds/linux/blob/master/drivers/mmc/host/sunxi-mmc.c (multi-block auto-stop)
- https://www.usb.org/document-library/mass-storage-bulk-only-10 (USB BOT)
- https://pid.codes/1209/0001/ (test PID policy)

Build: `bash firmware/msc/build.sh` (ARM GNU toolchain); test host BOT logic with `gcc -std=c11 -O2 firmware/msc/scsi.c firmware/msc/test_scsi.c -o /tmp/test-msc && /tmp/test-msc`. CI supplies the actual base64 firmware to the portable EXE. The repository placeholder cannot be launched. Native USB register behavior and Windows disk enumeration require physical testing.
