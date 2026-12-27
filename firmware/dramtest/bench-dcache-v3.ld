ENTRY(entry)
SECTIONS {
  . = 0x2000;
  .text : { KEEP(*(.text.entry)) *(.text*) *(.rodata*) }
  . = ALIGN(4);
  ASSERT(. <= 0x4000, "SRAM code overlaps mailbox")
  /DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) *(.comment*) *(.note*) *(.ARM.attributes*) }
}
