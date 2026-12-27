.syntax unified
.arm
.section .text.entry,"ax",%progbits
.global entry
.type entry,%function
entry:
    mrs r12,cpsr
    cpsid if
    isb
    mov r1,sp
    push {r4,r5,r12,lr}
    mov r0,r12
    bl bench_entry
    pop {r4,r5,r12,lr}
    msr cpsr_c,r12
    isb
    mrs r1,cpsr
    movw r0,#0x4040
    str r1,[r0,#116]
    dsb sy
    movw r1,#0x4e45
    movt r1,#0x444f
    str r1,[r0,#4]
    dsb sy
    bx lr
.size entry,.-entry
