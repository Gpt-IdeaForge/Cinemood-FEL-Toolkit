#ifndef CFT_SDMEDIA_H
#define CFT_SDMEDIA_H
#include <stdint.h>
#include "../sdidma/idma.h"
#define SD_MSC_MAGIC 0x37434453u
#define SD_MSC_WINDOW (128u*1024u)
#define SD_MSC_SECTORS (SD_MSC_WINDOW/512u)
#define SD_MSC_BUF0 0x49100000u
#define SD_MSC_BUF1 0x49200000u
#include "sdwrite.h"
typedef struct {uint32_t lba,blocks;unsigned ready;} sd_slot;
static inline uint32_t sd_window_start(uint32_t lba){return lba&~(SD_MSC_SECTORS-1);}
static inline uint32_t sd_window_blocks(uint32_t blocks,uint32_t start){
 if(start>=blocks)return 0;
 uint32_t n=blocks-start;return n>SD_MSC_SECTORS?SD_MSC_SECTORS:n;
}
static inline uint32_t sd_slot_addr(unsigned i){return i?SD_MSC_BUF1:SD_MSC_BUF0;}
static inline int sd_slot_contains(const sd_slot*s,uint32_t lba){return s->ready&&lba>=s->lba&&lba-s->lba<s->blocks;}
static inline uint32_t sd_slot_bytes(const sd_slot*s,uint32_t lba,uint32_t off,uint32_t remaining){
 if(!sd_slot_contains(s,lba)||off>=512)return 0;
 uint32_t avail=(s->blocks-(lba-s->lba))*512u-off;
 return avail<remaining?avail:remaining;
}
int sdmedia_init(uint32_t blocks,uint32_t rca,uint32_t crc0,unsigned writable);
void sdmedia_poll(void);
typedef enum { SD_SHUTDOWN_UNCERTAIN=-1, SD_SHUTDOWN_FAILED=0, SD_SHUTDOWN_DURABLE=1 } sd_shutdown_result;
/* Call only after USB DMA is proven stopped. Only DURABLE permits a normal reset. */
sd_shutdown_result sdmedia_shutdown(void (*progress)(void));
uint8_t *sdmedia_reserve(uint32_t lba,uint32_t bytes,uint32_t *available);
void sdmedia_commit(void);
void sdmedia_abort(void);
/* 1 = durable, 0 = pending, -1 = fault. Seal and drain in order. */
int sdmedia_flush(void);
unsigned sdmedia_fault(void);
unsigned sdmedia_writing(void);
unsigned sdmedia_fatal(void);
/* Return a pointer only in a completed bank. Zero means pending or fault.
 * Caller must not call again until any USB DMA using that pointer drains. */
const uint8_t *sdmedia_get(uint32_t lba,uint32_t off,uint32_t remaining,uint32_t *available);
unsigned sdmedia_dma_ok(const uint8_t*p,uint32_t n);
#endif
