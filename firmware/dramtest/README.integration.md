# DRAM initialization used by v0.5.0
The embedded internal/usbtest/dram_init.b64 is the 1540-byte helper verified
on the user's CINEMOOD IVI A33 with 1 GiB DDR3L, SHA-256
8620117b677535a4164ffef92d5aa8a35b9b2f9968a47385330295b99f5f6174.
Corresponding source: dram.c, start.S, dram.ld, build.sh (GPL-2.0-or-later,
COPYING). See experiment/dram for the measured register profile and V3 cache
benchmark. The host checks DCDC5 configuration 1.35 V without changing it.
