# A33 32-bit MMIO helper

This original ARM-state routine lives in the A33 FEL code scratch area at
0x1000, identified by [sunxi-tools soc_info.c](https://github.com/linux-sunxi/sunxi-tools/blob/master/soc_info.c).
The helper image is 64 bytes; its three 32-bit little-endian parameters start
at offset 40. Only the registers r0-r3 and condition flags are modified.
The host saves the original SRAM, verifies the image, and restores/verifies
the original bytes when a healthy diagnostic session ends. It never restores
after a reset/shutdown dispatch or after an interrupted protocol exchange.

```asm
.syntax unified
.arch armv7-a
.arm
    adr r0, params
    ldr r1, [r0]
    ldr r2, [r0, #4]
    cmp r2, #0
    ldreq r3, [r1]
    streq r3, [r0, #8]
    ldrne r3, [r0, #8]
    strne r3, [r1]
    dsb sy
    bx lr
params:
    .word 0, 0, 0
```

The Toolkit does not expose arbitrary MMIO or memory-write controls in the GUI.
