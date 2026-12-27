ENTRY(_start)
SECTIONS {
 . = 0x2000;
 .text : { KEEP(*(.text.start)) *(.text*) *(.rodata*) }
 .data : { *(.data*) }
 . = ALIGN(4);
 __bss_start = .;
 .bss (NOLOAD) : { *(.bss*) *(COMMON) . = ALIGN(4); }
 __bss_end = .;
 ASSERT(__bss_end <= 0x4c00, "Mass Storage payload overlaps reserved trace SRAM")
 /DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) *(.comment*) *(.note*) *(.eh_frame*) }
}
