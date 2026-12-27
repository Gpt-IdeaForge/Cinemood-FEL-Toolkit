/* SPDX-License-Identifier: GPL-2.0-or-later */
.syntax unified
.arch armv7-a
.arm
.section .text.start,"ax",%progbits
.global _start
_start:
    push {r4-r12,lr}
    bl dram_test
    dsb sy
    isb
    pop {r4-r12,pc}
