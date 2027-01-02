#ifndef CFT_SDMEDIA_H
#define CFT_SDMEDIA_H
#include <stdint.h>
#include "sdwrite.h"
#define SD_TRANSFER_MAX SD_WRITE_BYTES
#include "../sdidma/idma.h"
#define SD_MSC_MAGIC 0x37434453u
#define SD_MSC_WINDOW (1024u*1024u)
#define SD_MSC_READ_BASE (128u*1024u)
#define SD_MSC_SECTORS (SD_MSC_WINDOW/512u)
#define SD_MSC_BUF0 0x49100000u
#define SD_MSC_BUF1 0x49200000u
/* Separate NC banks, aligned to sections/SD sectors/cache lines. The
 * diagnostic is finished before MSC owns this scratch region. */
_Static_assert((SD_MSC_BUF0|SD_MSC_BUF1|SD_WRITE0|SD_WRITE1)%0x100000u==0,"bank alignment");
_Static_assert(SD_MSC_BUF0>=SD_A && SD_MSC_BUF0+SD_MSC_WINDOW<=SD_MSC_BUF1 &&
 SD_MSC_BUF1+SD_MSC_WINDOW<=SD_WRITE0 && SD_WRITE0+SD_WRITE_BYTES<=SD_WRITE1 &&
 SD_WRITE1+SD_WRITE_BYTES<=SD_A+SD_TEST_BYTES && SD_A+SD_TEST_BYTES<=SD_DESC &&
 SD_DESC+SD_DESC_MAX*sizeof(struct sd_desc)<=0x50000000u,"SD bank/descriptor layout");
typedef struct {uint32_t lba,blocks;unsigned ready;} sd_slot;
static inline uint32_t sd_window_start(uint32_t lba){return lba&~(SD_MSC_READ_BASE/512u-1u);}
static inline uint32_t sd_window_blocks(uint32_t blocks,uint32_t start,uint32_t requested){
 if(start>=blocks)return 0;
 // Preserve the tested 128 KiB minimum read-ahead for small requests;
 // larger sequential requests can use the full 1 MiB bank.
 uint32_t n=blocks-start;
 uint32_t want=requested>=SD_MSC_WINDOW?SD_MSC_SECTORS:(requested+511u)/512u;
 if(want<SD_MSC_READ_BASE/512u)want=SD_MSC_READ_BASE/512u;
 return n>want?want:n;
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
