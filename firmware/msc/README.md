# Experimental A33 SRAM USB MSC / Экспериментальный USB-накопитель

Private testing only. Test VID/PID 1209:0001 is not unique. Do not use it for production or redistributed devices: https://pid.codes/1209/0001/.

v0.3.4: default SD 24 MHz / 4-bit Default Speed, CMD17 only; USB Full Speed is the recommended profile, High Speed is a separate profile, and SD 12 MHz / 1-bit is a fallback. The host checks three sectors using the basic SD probe and then the actual native CMD17 reader (LBA 0, 16, 2048; all CRC32 values must match). The payload is staged and verified at 0x2000..0x4bff; 0x4c00..0x4fff is reserved for a volatile trace; config and preflight results are at 0x5000..0x505f. BROM stack region starts at 0x5c00; the gadget stack is 0x5b00. The existing entire image is backed up and restored after healthy preflight; after terminal launch there are no further host writes. The card remains read-only: WP=1, DATA PROTECT on media-changing requests, no SD write/erase callback. READ CAPACITY(16) reports a correct 64-bit last LBA; VPD 0x83 is supported. Small successful IN metadata replies may be padded to host length with relevant-data residue; otherwise short IN halts and waits for CLEAR_FEATURE before CSW. BOT reset flushes FIFOs while preserving halt/toggle until CLEAR_FEATURE; bulk waits are bounded by poll count. The helper does not exit on suspend/deconfiguration/reset; it attempts BROM FEL re-entry only on explicit SCSI eject after CSW or disconnect with invalid VBUS. Re-entry is not guaranteed; manual FEL entry may be required. The 1024-byte SRAM trace logs the last 62 events, with session serial and monotonically checked sequence. It is recovered read-only after genuine FEL reappears if preserved. BROM/power loss may overwrite it; external USBPcap capture is the fallback. No DRAM, NAND, SD writes or persistent settings. CMD18 and clock increases above 24 MHz are intentionally excluded from MSC while investigating stability.

Sources of register definitions and protocol:
- https://github.com/torvalds/linux/blob/master/drivers/usb/musb/sunxi.c (A33 controller register map)
- https://sources.debian.org/src/sunxi-tools/1.4.2%2Bgit20240825.4390ca-1/soc_info.c/ (A33 SRAM reserved regions)
- https://github.com/linux-sunxi/sunxi-tools/issues/111 (FEL re-entry and clean peripheral state)
- https://github.com/torvalds/linux/blob/master/drivers/mmc/host/sunxi-mmc.c (multi-block auto-stop)
- https://www.usb.org/document-library/mass-storage-bulk-only-10 (USB BOT)
- https://pid.codes/1209/0001/ (test PID policy)

Build: `bash firmware/msc/build.sh` (ARM GNU toolchain); test host BOT logic with `gcc -std=c11 -O2 firmware/msc/scsi.c firmware/msc/test_scsi.c -o /tmp/test-msc && /tmp/test-msc`. CI supplies the actual base64 firmware to the portable EXE. The repository placeholder cannot be launched. Native USB register behavior and Windows disk enumeration require physical testing.
