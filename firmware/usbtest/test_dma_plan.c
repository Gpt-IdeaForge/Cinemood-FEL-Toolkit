#include "dma_plan.h"
#include <assert.h>
#include <stdio.h>
int main(void){
 for(uint32_t blocks=RAM_MIN_BLOCKS;blocks<=RAM_MAX_BLOCKS;blocks*=2){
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
 puts("USB DMA plan: HS, alignment, short tail, size bounds and overflow verified");
}
