.syntax unified
.arch armv7-a
.arm
.section .text.start,"ax",%progbits
.global _start
_start:
    cpsid if
    push {r4,r5,lr}
    mov r4,sp
    ldr sp, =0x5b00
    ldr r0, =__bss_start
    ldr r1, =__bss_end
    mov r2,#0
1:  cmp r0,r1
    strlo r2,[r0],#4
    blo 1b
    dsb sy
    isb
    bl mass_main
    mov sp,r4
    pop {r4,r5,lr}
    cmp r0,#1
    bxne lr
    ldr pc, =0xffff0020
