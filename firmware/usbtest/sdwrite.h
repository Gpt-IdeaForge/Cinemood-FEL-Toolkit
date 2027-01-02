#ifndef CFT_SDWRITE_H
#define CFT_SDWRITE_H
#include <stdint.h>
/* Ordered, two-bank write-back queue. A reservation is exclusively owned
 * by USB until complete; it is never visible to SD DMA. A sealed bank is
 * immutable through card programming and CMD13 TRAN/READY. */
#define SD_WRITE_BYTES (4u*1024u*1024u)
#define SD_WRITE0 0x49300000u
#define SD_WRITE1 0x49700000u
typedef struct {uint32_t lba,bytes;unsigned sealed;} sd_write_bank;
typedef struct {sd_write_bank b[2];unsigned head,count;uint32_t reserved;} sd_write_queue;
static inline uint32_t sd_write_addr(unsigned i){return i?SD_WRITE1:SD_WRITE0;}
static inline unsigned sd_write_tail(const sd_write_queue*q){return (q->head+q->count-1u)&1u;}
static inline void sd_write_seal(sd_write_queue*q){
 if(q->count&&!q->reserved)q->b[sd_write_tail(q)].sealed=1;
}
static inline uint32_t sd_write_reserve(sd_write_queue*q,uint32_t lba,uint32_t max,uint32_t *addr){
 if(q->reserved||!max||(max&511u))return 0;
 unsigned t=sd_write_tail(q);
 if(q->count){
  sd_write_bank*b=&q->b[t];
  if(b->lba+b->bytes/512u!=lba)b->sealed=1;
  if(!b->sealed)goto found;
 }
 if(q->count==2)return 0;
 t=(q->head+q->count++)&1u;
 q->b[t]=(sd_write_bank){lba,0,0};
found:;
 sd_write_bank*b=&q->b[t];
 uint32_t room=SD_WRITE_BYTES-b->bytes;
 q->reserved=max<room?max:room;
 *addr=sd_write_addr(t)+b->bytes;
 return q->reserved;
}
static inline void sd_write_commit(sd_write_queue*q){
 if(!q->reserved)return;
 sd_write_bank*b=&q->b[sd_write_tail(q)];
 b->bytes+=q->reserved;q->reserved=0;
 if(b->bytes==SD_WRITE_BYTES)b->sealed=1;
}
static inline void sd_write_abort(sd_write_queue*q){
 if(!q->reserved)return;
 q->reserved=0;
 if(!q->b[sd_write_tail(q)].bytes)q->count--;
 sd_write_seal(q); // preserve already received chunks, discard only partial reservation
}
static inline unsigned sd_write_ready(const sd_write_queue*q){
 return q->count&&q->b[q->head].bytes&&q->b[q->head].sealed;
}
static inline void sd_write_pop(sd_write_queue*q){q->head^=1u;q->count--;}
#endif
