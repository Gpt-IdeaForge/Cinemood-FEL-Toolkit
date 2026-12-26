/*
 * CINEMOOD / Allwinner A33 native, read-only SD initialization probe.
 * A32 ARMv7-A, entry SRAM 0x2000, result SRAM 0x2600..0x26ff, sector bytes 0x2700..0x2cff.
 * Host sets up MMC2 at 0x01c11000, 200 or 400 kHz, one-bit bus, clock enabled.
 * No PMIC, DMA, flash writes, or erase commands. Read-only CMD17. Returns to FEL via LR.
 */
.syntax unified
.arch armv7-a
.arm
.text
.global sram_probe
.type sram_probe,%function
sram_probe:
    push {r4-r12,lr}
    movw r4,#0x1000
    movt r4,#0x01c1
    movw r5,#0x2600
    mov r6,#0
    mov r9,#0
    str r6,[r5,#0]
    str r6,[r5,#12]

    /* CMD0: initialize clocks and reset card protocol state */
    mov r8,#0
    movw r0,#0x8000
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lreturn1
    b .Lsend
.Lreturn1:
    cmp r2,#0
    bne .Lfinish_error

    /* CMD8, R7 echo */
    mov r8,#8
    movw r0,#0x0148
    movt r0,#0x8000
    movw r1,#0x01aa
    adr lr,.Lreturn2
    b .Lsend
.Lreturn2:
    cmp r2,#0
    bne .Lfinish_error
    str r0,[r5,#16]
    ubfx r3,r0,#0,#12
    movw r1,#0x01aa
    cmp r3,r1
    bne .Lbad_echo

    /* CMD55 + ACMD41(0): discover the voltage window */
    mov r8,#55
    movw r0,#0x0177
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lreturn3
    b .Lsend
.Lreturn3:
    cmp r2,#0
    bne .Lfinish_error
    str r0,[r5,#24]
    tst r0,#0x20
    beq .Lbad_app

    mov r8,#41
    movw r0,#0x0069
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lreturn4
    b .Lsend
.Lreturn4:
    cmp r2,#0
    bne .Lfinish_error
    str r0,[r5,#20]
    ands r7,r0,#0x00060000
    beq .Lbad_voltage
    orr r7,r7,#0x40000000
    str r7,[r5,#36]

    /* Native bounded poll: no host USB calls between command pairs. */
.Lagain:
    add r6,r6,#1
    str r6,[r5,#12]
    mov r8,#55
    movw r0,#0x0177
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lreturn5
    b .Lsend
.Lreturn5:
    cmp r2,#0
    bne .Lfinish_error
    str r0,[r5,#24]
    tst r0,#0x20
    beq .Lbad_app

    mov r8,#41
    movw r0,#0x0069
    movt r0,#0x8000
    mov r1,r7
    adr lr,.Lreturn6
    b .Lsend
.Lreturn6:
    cmp r2,#0
    bne .Lfinish_error
    str r0,[r5,#28]
    tst r0,#0x80000000
    bne .Lready
    movw r3,#1500
    cmp r6,r3
    bhs .Lstill_busy

    /* Short bounded software delay; deliberately no timer/clock writes. */
    movw r3,#0x4000
.Ldelay:
    subs r3,r3,#1
    bne .Ldelay
    b .Lagain

.Lready:
    tst r0,#0x40000000
    beq .Lbad_capacity
    /* CMD2 CID, CMD3 RCA, CMD7 card selection. */
    mov r8,#2
    movw r0,#0x01c2
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lcidret
    b .Lsend
.Lcidret:
    cmp r2,#0
    bne .Lfinish
    str r0,[r5,#44]
    ldr r0,[r4,#0x24]
    str r0,[r5,#64]
    ldr r0,[r4,#0x28]
    str r0,[r5,#68]
    ldr r0,[r4,#0x2c]
    str r0,[r5,#72]
    mov r8,#3
    movw r0,#0x0143
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lrcaret
    b .Lsend
.Lrcaret:
    cmp r2,#0
    bne .Lfinish
    str r0,[r5,#48]
    tst r0,#0xe000
    bne .Lbad_rca
    movw r3,#0
    movt r3,#0xffff
    ands r10,r0,r3
    beq .Lbad_rca
    /* Read CSD while in standby, after the RCA assignment. */
    mov r8,#9
    movw r0,#0x01c9
    movt r0,#0x8000
    mov r1,r10
    adr lr,.Lcsdret
    b .Lsend
.Lcsdret:
    cmp r2,#0
    bne .Lfinish
    str r0,[r5,#76]
    ldr r0,[r4,#0x24]
    str r0,[r5,#80]
    ldr r0,[r4,#0x28]
    str r0,[r5,#84]
    ldr r0,[r4,#0x2c]
    str r0,[r5,#88]
    /* CSD v2 only (SDHC/SDXC). The three fixed LBAs are in range. */
    and r3,r0,#0xc0000000
    cmp r3,#0x40000000
    bne .Lbad_capacity
    mov r8,#7
    movw r0,#0x0147
    movt r0,#0x8000
    mov r1,r10
    adr lr,.Lselectret
    b .Lsend
.Lselectret:
    cmp r2,#0
    bne .Lfinish
    movw r3,#0xffff
    movt r3,#0x001f
.Lselectbusy:
    ldr r0,[r4,#0x3c]
    str r0,[r5,#56]
    tst r0,#0x200
    beq .Lreadsetup
    subs r3,r3,#1
    bne .Lselectbusy
    mov r2,#9
    b .Lfinish
.Lreadsetup:
    mov r7,#0
    str r7,[r5,#92] /* completed sector count */
.Lnextsector:
    mov r11,#0
    str r11,[r5,#60]
    str r7,[r5,#40] /* last requested LBA */
    /* FIFO accessed by AHB; DMA remains disabled. */
    ldr r0,[r4,#0]
    orr r0,r0,#0x80000000
    str r0,[r4,#0]
    mov r0,#512
    str r0,[r4,#0x10]
    str r0,[r4,#0x14]
    mov r8,#17
    movw r0,#0x2351
    movt r0,#0x8000
    mov r1,r7
    adr lr,.Lreadret
    b .Lsend
.Lreadret:
    cmp r2,#0
    bne .Lfinish
    str r0,[r5,#52]
    movw r3,#0xe008
    movt r3,#0xfdff
    tst r0,r3
    bne .Lbad_r1
    movw r10,#0x2700
    ldr r0,[r5,#92]
    add r10,r10,r0,lsl #9
    mov r11,#0
    movw r3,#0xffff
    movt r3,#0x001f
    movw r12,#0xbfc2
.Lfifo:
    ldr r9,[r4,#0x38]
    tst r9,r12
    bne .Ldata_irq
    ldr r0,[r4,#0x3c]
    str r0,[r5,#56]
    tst r0,#4
    bne .Lfifo_wait
    ldr r0,[r4,#0x200]
    str r0,[r10]
    add r10,r10,#4
    add r11,r11,#4
    str r11,[r5,#60]
    cmp r11,#512
    beq .Ldata_done
.Lfifo_wait:
    subs r3,r3,#1
    bne .Lfifo
    mov r2,#11
    b .Lfinish
.Ldata_done:
    movw r3,#0xffff
    movt r3,#0x001f
.Ldonepoll:
    ldr r9,[r4,#0x38]
    tst r9,r12
    bne .Ldata_irq
    tst r9,#8
    bne .Lsector_ok
    subs r3,r3,#1
    bne .Ldonepoll
    mov r2,#12
    b .Lfinish
.Lsector_ok:
    ldr r0,[r5,#92]
    add r0,r0,#1
    str r0,[r5,#92]
    cmp r0,#3
    beq .Lsuccess
    mov r7,#16
    cmp r0,#2
    moveq r7,#2048
    b .Lnextsector
.Ldata_irq:
    mov r2,#13
    b .Lfinish
.Lbad_rca:
    mov r2,#8
    b .Lfinish
.Lbad_r1:
    mov r2,#10
    b .Lfinish
.Lsuccess:
    mov r2,#0
    b .Lfinish
.Lstill_busy:
    mov r2,#1
    b .Lfinish
.Lbad_echo:
    mov r2,#4
    b .Lfinish
.Lbad_app:
    mov r2,#5
    b .Lfinish
.Lbad_voltage:
    mov r2,#6
    b .Lfinish
.Lbad_capacity:
    mov r2,#7
    b .Lfinish
.Lfinish_error:
    /* r2 := 2 (bounded poll timeout) or 3 (controller IRQ error) */
.Lfinish:
    str r2,[r5,#4]
    str r8,[r5,#8]
    str r9,[r5,#32]
    /* Publish completion marker last. */
    dsb sy
    movw r3,#0x5233
    movt r3,#0x5344
    str r3,[r5,#0]
    dsb sy
    pop {r4-r12,lr}
    bx lr

/* Inputs r0 CMD flags + index, r1 argument, r4 controller;
 * outputs r0 RESP0 on success; r2 status; r9 RINT.
 * Only MMC command and interrupt-clear registers are written.
 */
.Lsend:
    mvn r3,#0
    str r3,[r4,#0x38]
    str r1,[r4,#0x1c]
    str r0,[r4,#0x18]
    dsb sy
    movw r3,#0xffff
    movw r12,#0xbfc2
.Lpoll:
    ldr r9,[r4,#0x38]
    tst r9,r12
    bne .Lirq_error
    tst r9,#4
    bne .Ldone
    subs r3,r3,#1
    bne .Lpoll
    mov r2,#2
    bx lr
.Lirq_error:
    mov r2,#3
    bx lr
.Ldone:
    ldr r0,[r4,#0x20]
    mov r2,#0
    bx lr
.size sram_probe, .-sram_probe
