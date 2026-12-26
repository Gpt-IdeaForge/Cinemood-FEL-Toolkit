# Experimental A33 SRAM USB MSC / Экспериментальный USB-накопитель

Private testing only. Test VID/PID 1209:0001 is not unique. Do not use it for production or redistributed devices: https://pid.codes/1209/0001/.

The host validates the card using the existing SDHC/SDXC probe, checks the inherited 12 MHz/1-bit readback where available, stages a verified image in 0x2000..0x4fff and config in 0x5000..0x501f, and hands control to the gadget. BootROM stack region starts at 0x5c00; gadget uses its own stack at 0x5b00 and does not return. No DRAM, NAND, SD writes or system settings are required. On failed/unconfirmed handoff re-enter FEL physically. Full Speed PIO, BOT, one LUN; no writable export. SCSI sends DATA PROTECT for media-changing commands, advertises WP in MODE SENSE, and only exposes a fixed CMD17 read callback.

Sources of register definitions and protocol:
- https://github.com/torvalds/linux/blob/master/drivers/usb/musb/sunxi.c (A33 controller register map)
- https://sources.debian.org/src/sunxi-tools/1.4.2%2Bgit20240825.4390ca-1/soc_info.c/ (A33 SRAM reserved regions)
- https://www.usb.org/document-library/mass-storage-bulk-only-10 (USB BOT)
- https://pid.codes/1209/0001/ (test PID policy)

Build: `bash firmware/msc/build.sh` (ARM GNU toolchain); test host BOT logic with `gcc -std=c11 -O2 firmware/msc/scsi.c firmware/msc/test_scsi.c -o /tmp/test-msc && /tmp/test-msc`. CI supplies the actual base64 firmware to the portable EXE. The repository placeholder cannot be launched. Native USB register behavior and Windows disk enumeration require physical testing.
