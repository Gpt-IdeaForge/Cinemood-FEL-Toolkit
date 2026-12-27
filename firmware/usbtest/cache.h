#ifndef CFT_CACHE_H
#define CFT_CACHE_H
#include <stdint.h>
int cache_enable(uint32_t blocks);
uint32_t timer32(void);
void cache_publish_ramdisk(void);
#endif
