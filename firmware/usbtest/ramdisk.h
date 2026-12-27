#ifndef CFT_RAMDISK_H
#define CFT_RAMDISK_H
#include <stdint.h>
#define RAM_BASE 0x48000000u
#define RAM_BLOCKS 262144u
#define RAM_BYTES (RAM_BLOCKS*512u)
#define RAM_CONFIG 0x5000u
#define RAM_MAGIC 0x354d4152u
/* No SD access. The only permitted disk size has been verified on hardware. */
int ramdisk_init(uint8_t *disk,unsigned fill);
#endif
