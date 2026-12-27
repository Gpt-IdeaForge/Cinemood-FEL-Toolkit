ENTRY(_start)
SECTIONS {
 . = 0x2000;
 .text : { KEEP(*(.text.start)) *(.text*) *(.rodata*) }
 .data : { *(.data*) }
 .bss (NOLOAD) : { *(.bss*) *(COMMON) }
 ASSERT(. <= 0x3000, "DRAM helper overlaps diagnostic mailbox")
 ASSERT(SIZEOF(.bss) == 0, "unexpected uninitialized storage")
 /DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) *(.comment*) *(.note*) *(.eh_frame*) }
}
