#ifndef CFT_CACHE_H
#define CFT_CACHE_H
#include <stdint.h>
int cache_enable(uint32_t blocks);
uint32_t timer32(void);
void cache_publish_ramdisk(void);
int cache_ramdisk_nc(uint32_t blocks);
void cache_rx_range(uint32_t address,uint32_t length,int prepare);
#endif
