#ifndef CFT_USB_DMA_PLAN_H
#define CFT_USB_DMA_PLAN_H
#include "ramdisk.h"
#include <stdint.h>
/* Controller DMA uses physical DRAM and complete HS packets only.
 * Limit a transaction so a stalled host cannot monopolize an unbounded
 * transfer. PIO handles metadata, short/FS transfers and the tail. */
#define CFT_DMA_MAX (128u * 1024u)
static inline uint32_t dma_chunk(uint32_t address,uint32_t remaining,uint32_t blocks,unsigned packet){
 if(!ramdisk_size_ok(blocks)||packet!=512||address<RAM_BASE||(address&511u))return 0;
 uint32_t size=blocks*512u,off=address-RAM_BASE;
 if(off>=size||remaining>size-off||remaining<4096u)return 0;
 uint32_t len=remaining<CFT_DMA_MAX?remaining:CFT_DMA_MAX;
 return len&~511u;
}
#endif
