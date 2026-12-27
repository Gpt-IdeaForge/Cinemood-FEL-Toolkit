/*
 * CINEMOOD A33 selected-card, read-only extension. No SD write commands.
 * Code 0x2000, result 0x2600.., config at 0x26c0, scratch data at 0x2700.
 * op 0 = card status/SCR/SD status, op 1 = sequential CMD17 reads + word sum,
 * op 2/5 = select 4/1-bit bus; op 3/4 = CMD6 check/switch High Speed.
 * Only volatile card settings are changed; no media writes.
 * Only called after the original probe has selected the card.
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
    mov r9,#0
    mov r8,#0
    ldr r0,[r5,#0xc0]
    cmp r0,#0
    beq .Linfo
    cmp r0,#1
    beq .Lread_init
    cmp r0,#2
    beq .Lwide
    cmp r0,#5
    beq .Lwide
    cmp r0,#3
    beq .Lswitch
    cmp r0,#4
    beq .Lswitch
    mov r2,#14
    b .Lfinish

.Linfo:
    /* CMD13: card status with assigned RCA. */
    mov r8,#13
    movw r0,#0x014d
    movt r0,#0x8000
    ldr r1,[r5,#0xc4]
    adr lr,.Lc1
    b .Lsend
.Lc1:
    cmp r2,#0
    bne .Lfinish
    str r0,[r5,#32]
    mov r3,#1
    str r3,[r5,#36]
    adr lr,.Lc2
    b .Lcheck_r1
.Lc2:
    cmp r2,#0
    bne .Lfinish
    /* ACMD51, 8 bytes SCR. */
    adr lr,.Lc3
    b .Lapp
.Lc3:
    cmp r2,#0
    bne .Lfinish
    mov r6,#8
    movw r10,#0x2700
    mov r8,#51
    movw r0,#0x2373
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lc4
    b .Ldata
.Lc4:
    cmp r2,#0
    bne .Lfinish
    mov r3,#3
    str r3,[r5,#36]
    /* ACMD13, 64 bytes SD Status. */
    adr lr,.Lc5
    b .Lapp
.Lc5:
    cmp r2,#0
    bne .Lfinish
    mov r6,#64
    movw r10,#0x2710
    mov r8,#13
    movw r0,#0x234d
    movt r0,#0x8000
    mov r1,#0
    adr lr,.Lc6
    b .Ldata
.Lc6:
    cmp r2,#0
    bne .Lfinish
    mov r3,#7
    str r3,[r5,#36]
    b .Lsuccess

.Lwide:
    adr lr,.Lc7
    b .Lapp
.Lc7:
    cmp r2,#0
    bne .Lfinish
    mov r8,#6
    movw r0,#0x0146
    movt r0,#0x8000
    ldr r1,[r5,#0xc0]
    cmp r1,#2
    movne r1,#0
    adr lr,.Lc8
    b .Lsend
.Lc8:
    cmp r2,#0
    bne .Lfinish
    adr lr,.Lc9
    b .Lcheck_r1
.Lc9:
    cmp r2,#0
    bne .Lfinish
    ldr r0,[r5,#0xc0]
    cmp r0,#2
    moveq r0,#1
    movne r0,#0
    str r0,[r4,#0x0c] /* host width follows card */
    dsb sy
    mov r3,#8
    str r3,[r5,#36]
    b .Lsuccess

/* Plain CMD6 (not ACMD6): group 1 function 1, all others unchanged.
 * Return the complete 64-byte Switch Function Status for host validation.
 * Both CHECK and SWITCH are read-data commands; no sector writes.
 */
.Lswitch:
    mov r6,#64
    movw r10,#0x2780
    mov r8,#6
    movw r0,#0x2346
    movt r0,#0x8000
    movw r1,#0xfff1
    movt r1,#0x00ff
    ldr r3,[r5,#0xc0]
    cmp r3,#4
    orreq r1,r1,#0x80000000
    adr lr,.Lswitch_done
    b .Ldata
.Lswitch_done:
    cmp r2,#0
    bne .Lfinish
    mov r3,#16
    str r3,[r5,#36]
    b .Lsuccess

.Lread_init:
    ldr r7,[r5,#0xcc]
    cmp r7,#4
    blo .Lbad_parameter
    tst r7,#3
    bne .Lbad_parameter
    cmp r7,#0x200000
    bhi .Lbad_parameter
    str r7,[r5,#44]
    ldr r0,[r5,#0xc8]
    str r0,[r5,#40]
.Lread_next:
    ldr r1,[r5,#40]
    mov r6,#512
    movw r10,#0x2700
    mov r8,#17
    movw r0,#0x2351
    movt r0,#0x8000
    adr lr,.Lc10
    b .Ldata
.Lc10:
    cmp r2,#0
    bne .Lfinish
    /* Preserve the first complete sector for independent host CRC32. */
    ldr r0,[r5,#12]
    cmp r0,#0
    bne .Lsum_init
    movw r10,#0x2700
    movw r11,#0x2900
    mov r3,#128
.Lfirst:
    ldr r0,[r10]
    str r0,[r11]
    add r10,r10,#4
    add r11,r11,#4
    subs r3,r3,#1
    bne .Lfirst
.Lsum_init:
    /* Sum only the requested bytes, not padding after the boot image. */
    ldr r7,[r5,#44]
    mov r6,#512
    cmp r7,r6
    movlo r6,r7
    mov r3,r6
    movw r10,#0x2700
    ldr r11,[r5,#28]
.Lsum:
    ldr r0,[r10]
    add r10,r10,#4
    add r11,r11,r0
    subs r3,r3,#4
    bne .Lsum
    str r11,[r5,#28]
    ldr r0,[r5,#12]
    add r0,r0,#1
    str r0,[r5,#12]
    subs r7,r7,r6
    str r7,[r5,#44]
    beq .Lsuccess
    ldr r0,[r5,#40]
    add r0,r0,#1
    str r0,[r5,#40]
    b .Lread_next
.Lbad_parameter:
    mov r2,#14
    b .Lfinish
.Lsuccess:
    mov r2,#0
.Lfinish:
    str r2,[r5,#4]
    str r8,[r5,#8]
    str r9,[r5,#20]
    dsb sy
    movw r3,#0x5233
    movt r3,#0x5344
    str r3,[r5,#0]
    dsb sy
    pop {r4-r12,lr}
    bx lr

/* APP_CMD with RCA, validate both R1 and APP_CMD bit. */
.Lapp:
    push {lr}
    mov r8,#55
    movw r0,#0x0177
    movt r0,#0x8000
    ldr r1,[r5,#0xc4]
    adr lr,.Lc11
    b .Lsend
.Lc11:
    cmp r2,#0
    bne .Lappret
    adr lr,.Lc12
    b .Lcheck_r1
.Lc12:
    cmp r2,#0
    bne .Lappret
    tst r0,#0x20
    moveq r2,#5
.Lappret:
    pop {lr}
    bx lr

.Lcheck_r1:
    str r0,[r5,#16]
    movw r3,#0xe008
    movt r3,#0xfdff
    tst r0,r3
    movne r2,#10
    bx lr

/* r0 command, r1 argument, r6 exact bytes, r10 destination.
 * Native PIO, no DMA, single block, controller validates wire CRC. */
.Ldata:
    push {lr}
    ldr r3,[r4,#0]
    orr r3,r3,#0x80000000
    str r3,[r4,#0]
    str r6,[r4,#0x10]
    str r6,[r4,#0x14]
    mov r11,#0
    str r11,[r5,#24]
    adr lr,.Lc13
    b .Lsend
.Lc13:
    cmp r2,#0
    bne .Ldataret
    adr lr,.Lc14
    b .Lcheck_r1
.Lc14:
    cmp r2,#0
    bne .Ldataret
    movw r3,#0xffff
    movt r3,#0x001f
    movw r12,#0xbfc2
.Lfifo:
    ldr r9,[r4,#0x38]
    tst r9,r12
    bne .Ldata_irq
    ldr r0,[r4,#0x3c]
    tst r0,#4
    bne .Lfifo_wait
    ldr r0,[r4,#0x200]
    str r0,[r10]
    add r10,r10,#4
    add r11,r11,#4
    str r11,[r5,#24]
    cmp r11,r6
    beq .Ldata_done
.Lfifo_wait:
    subs r3,r3,#1
    bne .Lfifo
    mov r2,#11
    b .Ldataret
.Ldata_done:
    movw r3,#0xffff
    movt r3,#0x001f
.Ldonepoll:
    ldr r9,[r4,#0x38]
    tst r9,r12
    bne .Ldata_irq
    tst r9,#8
    bne .Ldataret
    subs r3,r3,#1
    bne .Ldonepoll
    mov r2,#12
    b .Ldataret
.Ldata_irq:
    mov r2,#13
.Ldataret:
    pop {lr}
    bx lr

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
