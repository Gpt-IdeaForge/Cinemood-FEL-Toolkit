#ifndef CFT_RAMDISK_H
#define CFT_RAMDISK_H
#include <stdint.h>
#define RAM_BASE 0x48000000u
#define RAM_CONFIG 0x5000u
#define RAM_MAGIC 0x374d4152u
#define RAM_MIN_BLOCKS 262144u
#define RAM_MAX_BLOCKS 1048576u
static inline int ramdisk_size_ok(uint32_t n){return n==RAM_MIN_BLOCKS||n==2*RAM_MIN_BLOCKS||n==RAM_MAX_BLOCKS;}
/* No SD access. Caller validates the measured 1 GiB board and memory range. */
int ramdisk_init(uint8_t *disk,uint32_t blocks,unsigned fill,uint32_t seed);
#endif
