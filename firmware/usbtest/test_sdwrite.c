#include "sdwrite.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>

/* Model service ordering independent of the physical DMA controller. */
static void reserve(sd_write_queue*q,uint32_t lba,uint32_t bytes,uint32_t expected,unsigned bank,uint32_t off){
 uint32_t addr=0;
 assert(sd_write_reserve(q,lba,bytes,&addr)==expected);
 assert(addr==sd_write_addr(bank)+off);
}
int main(void){
 sd_write_queue q={0};uint32_t a=0;
 /* Windows 64 KiB WRITEs coalesce into one full 4 MiB CMD25. */
 for(unsigned i=0;i<SD_WRITE_BYTES/65536;i++){
  reserve(&q,1000+i*128,65536,65536,0,i*65536);
  assert(!sd_write_ready(&q));
  sd_write_commit(&q);
 }
 assert(q.count==1&&sd_write_ready(&q)&&q.b[0].lba==1000&&q.b[0].bytes==SD_WRITE_BYTES);
 /* Active SD bank must remain immutable while USB receives the other bank. */
 reserve(&q,(1000+SD_WRITE_BYTES/512),131072,131072,1,0);
 assert(sd_write_ready(&q)&&q.b[0].bytes==SD_WRITE_BYTES);
 sd_write_seal(&q);assert(!q.b[1].sealed); // cannot seal a live reservation
 sd_write_commit(&q);
 for(unsigned i=1;i<SD_WRITE_BYTES/131072;i++){reserve(&q,(1000+SD_WRITE_BYTES/512)+i*256,131072,131072,1,i*131072);sd_write_commit(&q);}
 assert(q.count==2&&q.b[1].sealed);
 assert(!sd_write_reserve(&q,(1000+2*SD_WRITE_BYTES/512),512,&a)); // backpressure, not overwrite
 sd_write_pop(&q); // only after CMD13 ready
 reserve(&q,(1000+2*SD_WRITE_BYTES/512),512,512,0,0);
 sd_write_pop(&q); // other bank can finish while USB has a live reservation
 assert(q.count==1&&q.head==0&&!sd_write_ready(&q));
 sd_write_commit(&q);
 assert(!sd_write_ready(&q));
 sd_write_seal(&q);assert(sd_write_ready(&q)&&q.b[0].lba==(1000+2*SD_WRITE_BYTES/512)&&q.b[0].bytes==512);
 sd_write_pop(&q);assert(!q.count);
 /* Noncontiguous data retains order, even when overwriting earlier LBA. */
 reserve(&q,80,512,512,1,0);sd_write_commit(&q);
 reserve(&q,7,512,512,0,0);assert(sd_write_ready(&q));
 assert(q.b[q.head].lba==80&&q.b[q.head].bytes==512);
 sd_write_commit(&q);sd_write_pop(&q);sd_write_seal(&q);
 assert(sd_write_ready(&q)&&q.b[q.head].lba==7);sd_write_pop(&q);
 /* A USB reset discards only the uncommitted reservation, never prior
  * accepted bytes. An empty aborted bank must not queue a phantom write. */
 reserve(&q,500,512,512,1,0);sd_write_commit(&q);
 reserve(&q,501,512,512,1,512);sd_write_abort(&q);
 assert(q.count==1&&sd_write_ready(&q)&&q.b[q.head].bytes==512);
 sd_write_pop(&q);
 reserve(&q,42,512,512,0,0);sd_write_abort(&q);
 assert(!q.count&&!q.reserved&&!sd_write_ready(&q));
 assert(!sd_write_reserve(&q,100,513,&a));
 puts("PASS: write-back coalescing, concurrent ownership, backpressure, order, flush, abort");
 return 0;
}
