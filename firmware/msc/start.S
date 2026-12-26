.syntax unified
.arch armv7-a
.arm
.section .text.start,"ax",%progbits
.global _start
_start:
    cpsid if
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
2:  b 2b
