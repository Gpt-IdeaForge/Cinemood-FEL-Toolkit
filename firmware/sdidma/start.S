.syntax unified
.arch armv7-a
.arm
.section .text.start,"ax",%progbits
.global _start
_start:
    push {r4-r12,lr}
    mrs r4,cpsr
    cpsid if
    bl sd_main
    /* Restore interrupt masks and original callee-saved registers. */
    msr cpsr_c,r4
    pop {r4-r12,lr}
    bx lr
