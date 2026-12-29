ENTRY(_start)
SECTIONS {
 . = 0x2000;
 .text : { KEEP(*(.text.start)) *(.text*) *(.rodata*) }
 .data : { *(.data*) }
 . = ALIGN(4);
 .bss (NOLOAD) : { *(.bss*) *(COMMON) . = ALIGN(4); }
 ASSERT(. <= 0x4700, "SD IDMA code overlaps configuration")
 /DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) *(.comment*) *(.note*) *(.eh_frame*) }
}
