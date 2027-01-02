/* Compile the real backend on a host with mocked MMIO and timer. This is
 * an ownership/state regression test, not MMC timing or electrical proof. */
#define CFT_SD_TEST
#include "sdmedia.c"
#include <assert.h>
#include <stdio.h>
#include <string.h>
struct sd_desc sd_test_desc[SD_DESC_MAX];
static uint32_t regs[64],ticks;
static unsigned stuck_stop,cmd_error,write_error,cmd_writes,cmd_reads;
volatile uint32_t *sd_test_mmio(uint32_t address){
 assert(address>=0x01c11000u&&address<0x01c11100u&&(address&3u)==0);
 return &regs[(address-0x01c11000u)/4u];
}
uint32_t timer32(void){ticks+=24000u;return ticks;}
void sd_test_sync(void){
 if(!stuck_stop)R(GCTRL)&=~6u;
 R(DMAC)&=~1u;
 if(R(CMD)&(1u<<31)){
  unsigned op=R(CMD)&63u;
  R(CMD)&=~(1u<<31);
  R(RESP)=0x900u;
  if(op==13){R(RINT)=cmd_error?0x100u:4u;return;}
  assert(op==18||op==24||op==25);
  if(op==18){cmd_reads++;R(RINT)=0x400cu;R(IDST)=2;}
  else{cmd_writes++;R(RINT)=write_error?0x80u:0x400cu;R(IDST)=1;}
  assert(count>0&&count<=SD_DESC_MAX);
  assert(sd_test_desc[count-1].next==0);
  for(unsigned i=0;i<count;i++)sd_test_desc[i].flags&=~SD_OWN;
 }
}
static void reset_test(void){
 memset(regs,0,sizeof(regs));memset(slot,0,sizeof(slot));
 memset(&queue,0,sizeof(queue));memset(sd_test_desc,0,sizeof(sd_test_desc));
 ticks=0;dirty_at=0;capacity=62361600;rca=0x13880000;
 active=bank=count=last_used=fault=fatal=write_uncertain=0;allow_write=1;
 stuck_stop=cmd_error=write_error=cmd_writes=cmd_reads=0;
}
static void enqueue(uint32_t lba,uint32_t bytes){
 uint32_t n=0;assert(sdmedia_reserve(lba,bytes,&n)&&n==bytes);sdmedia_commit();sd_write_seal(&queue);
}
int main(void){
 reset_test();assert(sdmedia_flush()==1&&sdmedia_shutdown(0)==SD_SHUTDOWN_DURABLE);
 reset_test();enqueue(200,65536);fault=1;
 assert(sdmedia_flush()==-1);
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_FAILED&&queue.count==1&&queue.b[queue.head].bytes==65536&&!cmd_writes);
 // A later READY response cannot retroactively make a failed write durable.
 write_uncertain=1;
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_FAILED&&write_uncertain&&queue.count==1);
 reset_test();enqueue(20,512);fault=fatal=write_uncertain=1;
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_UNCERTAIN&&queue.count==1&&!cmd_writes);
 reset_test();enqueue(20,512);fault=write_uncertain=1;R(STATUS)=0x200;
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_UNCERTAIN&&queue.count==1);
 reset_test();enqueue(20,65536);enqueue(300,65536);
 assert(sdmedia_flush()==0&&queue.count==2);
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_DURABLE&&queue.count==0&&!write_uncertain&&cmd_writes==2);
 // Full 4 MiB banks use all 128 descriptors and remain independently
 // owned. The second bank may be populated while the first is programming.
 reset_test();enqueue(200,SD_WRITE_BYTES);sdmedia_poll();
 assert(active==WRITE_ACTIVE&&count==128&&cmd_writes==1);
 enqueue(200+SD_WRITE_BYTES/512,SD_WRITE_BYTES);
 assert(queue.count==2&&sdmedia_flush()==0);
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_DURABLE&&cmd_writes==2&&!queue.count);
 // Read misses use the adaptive window; no returned pointer until IDMA
 // and CMD13 finish. A completed bank is never reused by next-bank prefetch.
 reset_test();uint32_t avail=0;
 assert(!sdmedia_get(0,0,4096,&avail)&&active==READ_ACTIVE&&count==4);
 sdmedia_poll();assert(!active&&slot[1].ready);
 const uint8_t*ptr=sdmedia_get(0,0,4096,&avail);
 assert((uintptr_t)ptr==SD_MSC_BUF1&&avail==4096&&active==READ_ACTIVE&&bank==0);
 sdmedia_poll();assert(slot[0].ready&&slot[1].ready&&cmd_reads==2);
 reset_test();
 assert(!sdmedia_get(0,0,SD_MSC_WINDOW,&avail)&&count==32);
 sdmedia_poll();ptr=sdmedia_get(0,0,SD_MSC_WINDOW,&avail);
 assert((uintptr_t)ptr==SD_MSC_BUF1&&avail==SD_MSC_WINDOW&&bank==0&&count==32);
 assert(sdmedia_dma_ok(ptr,SD_MSC_WINDOW)&&!sdmedia_dma_ok(ptr,SD_MSC_WINDOW+512));
 sdmedia_poll();assert(slot[0].ready&&slot[1].ready);
 // Read-after-write must drain accepted banks and invalidate prefetched data.
 enqueue(0,512);assert(!sdmedia_get(0,0,512,&avail)&&!avail);
 sdmedia_poll();assert(!slot[0].ready&&!slot[1].ready&&active==WRITE_ACTIVE);
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_DURABLE);
 // A USB reservation is not an acknowledged write. Partial reception may
 // be abandoned, but committed bytes in the same bank must still drain.
 reset_test();uint32_t n=0;
 assert(sdmedia_reserve(20,65536,&n)&&n==65536);sdmedia_commit();
 assert(sdmedia_reserve(148,512,&n)&&n==512);
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_DURABLE&&!queue.reserved&&!queue.count&&cmd_writes==1);
 reset_test();assert(sdmedia_reserve(20,512,&n));
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_DURABLE&&!queue.reserved&&!queue.count&&!cmd_writes);
 // Inject a transfer error and confirm no automatic retry or second write.
 reset_test();enqueue(20,65536);enqueue(300,65536);write_error=1;
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_FAILED&&fault&&write_uncertain&&queue.count==2&&cmd_writes==1);
 assert(sdmedia_flush()==-1&&!sdmedia_reserve(999,512,&n));
 // Failure to stop the controller is terminal, even if card READY looks true.
 reset_test();enqueue(20,65536);stuck_stop=1;
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_UNCERTAIN&&fault&&fatal&&queue.count==1&&!cmd_writes);
 // CMD13 failure after transfer completion retains the uncertain bank.
 reset_test();enqueue(20,65536);cmd_error=1;
 assert(sdmedia_shutdown(0)==SD_SHUTDOWN_UNCERTAIN&&fault&&write_uncertain&&queue.count==1&&cmd_writes==1);
 puts("PASS: actual SD backend shutdown/flush, dirty fault, two-bank drain, reservation cancellation, transfer/stop/CMD13 failures; mocked MMIO");
 return 0;
}
