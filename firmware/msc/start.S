.syntax unified
.arch armv7-a
.arm
.section .text.start,"ax",%progbits
.global _start
_start:
    push {r4,r5,r6,lr}
    mrs r5,cpsr
    cpsid if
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
    cmp r0,#1
    beq 2f
    mov r12,r5
    pop {r4,r5,r6,lr}
    msr cpsr_c,r12
    bx lr
2:  pop {r4,r5,r6,lr}
    ldr pc, =0xffff0020
