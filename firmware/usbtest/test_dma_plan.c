#include "dma_plan.h"
#include "msc_timeout.h"
#include <assert.h>
#include <stdio.h>
static uint8_t regs[2]={0x03,0},trace[6];static unsigned samples,endpoint;
#define RXCSR 0
#define R8(o) regs[(o)]
static void sel(unsigned ep){endpoint=ep;}
static void barrier(void){assert(samples<6);trace[samples++]=regs[1];}
#include "dma_rx.h"
static void rx_config(void){
 assert(CFT_DMA_RX_CONFIG==0x02000012u);
 dma_rx_enable();dma_rx_disable();
 assert(endpoint==2&&samples==6&&regs[0]==3&&regs[1]==0);
 assert(trace[0]==8&&trace[1]==0xa8&&trace[2]==0xa0&&trace[3]==0xa8&&trace[4]==8&&trace[5]==0);
 puts("RX DMA direction, EP2, AUTO_CLEAR/mode toggle and low-byte preservation verified");
}
int main(void){
 rx_config();
 const uint32_t sizes[]={RAM_MIN_BLOCKS,2*RAM_MIN_BLOCKS,4*RAM_MIN_BLOCKS,RAM_MAX_BLOCKS};
 for(unsigned i=0;i<sizeof(sizes)/sizeof(sizes[0]);i++){
  uint32_t blocks=sizes[i];
  uint32_t end=RAM_BASE+blocks*512u;
  assert(dma_chunk(RAM_BASE,512,blocks,512)==0);
  assert(dma_chunk(RAM_BASE,4096,blocks,512)==4096);
  assert(dma_chunk(RAM_BASE,4097,blocks,512)==4096);
  assert(dma_chunk(RAM_BASE,512*1024,blocks,512)==CFT_DMA_MAX);
  assert(dma_chunk(end-4096,4096,blocks,512)==4096);
  assert(!dma_chunk(end-4096,4097,blocks,512));
  assert(!dma_chunk(end,4096,blocks,512));
  assert(!dma_chunk(RAM_BASE-512,4096,blocks,512));
  assert(!dma_chunk(RAM_BASE+4,4096,blocks,512));
  assert(!dma_chunk(RAM_BASE,4096,blocks,64));
  assert(!dma_chunk(RAM_BASE,0xffffffffu,blocks,512));
 }
 assert(!dma_chunk(RAM_BASE,4096,0,512));
 assert(RAM_BASE+RAM_MAX_BLOCKS*512u==RAM_END-RAM_TOP_RESERVE);
 assert(!ramdisk_size_ok(RAM_MAX_BLOCKS+1));
 // A 29 s pause is allowed, a 30 s pause expires, including timer wrap.
 const uint32_t since=0xffff0000u;
 assert(!msc_host_wait_expired(since+29u*24000000u,since));
 assert(!msc_host_wait_expired(since+CFT_MSC_HOST_WAIT-1u,since));
 assert(msc_host_wait_expired(since+CFT_MSC_HOST_WAIT,since));
 puts("USB DMA plan: HS, alignment, short tail, size bounds and overflow verified");
}
