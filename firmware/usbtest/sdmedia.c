/* A33 MMC2 backend for MSC. Register sequence matches the
 * hardware-tested 0.6.1 CMD18 IDMA diagnostic. Normal NC DMA buffers.
 * At most one SD DMA and one USB DMA; the receiving bank is never exposed. */
#include "sdmedia.h"
#include "cache.h"
#ifdef CFT_SD_TEST
volatile uint32_t *sd_test_mmio(uint32_t address);
void sd_test_sync(void);
#define MM(a) (*sd_test_mmio(a))
#else
#define MM(a) (*(volatile uint32_t *)(uintptr_t)(a))
#endif
#define R(o) MM(0x01c11000u+(o))
enum {GCTRL=0,CLKCR=4,WIDTH=0xc,CMD=0x18,ARG=0x1c,RESP=0x20,RINT=0x38,STATUS=0x3c,DMAC=0x80,DLBA=0x84,IDST=0x88,IDIE=0x8c};
#ifdef CFT_SD_TEST
extern struct sd_desc sd_test_desc[SD_DESC_MAX];
#define DESC ((volatile struct sd_desc *)sd_test_desc)
#else
#define DESC ((volatile struct sd_desc *)(uintptr_t)SD_DESC)
#endif
#define R1ERR 0xfdffe008u
#define SECOND 24000000u
#define SD_WRITE_TIMEOUT (30u*SECOND)
static sd_slot slot[2];
static sd_write_queue queue;
static uint32_t dirty_at;
enum {READ_ACTIVE=1,WRITE_ACTIVE,WRITE_BUSY,WRITE_STATUS};
static uint32_t capacity,rca,started;
static unsigned count; // up to 128 descriptors for a 4 MiB write
static uint8_t active,bank,last_used,fault,fatal,write_uncertain,allow_write;
static inline void sync(void){
#ifdef CFT_SD_TEST
 sd_test_sync();
#else
 __asm__ volatile("dsb sy":::"memory");
#endif
}
static int waitclear(unsigned a,uint32_t mask){
 uint32_t t=timer32();while(R(a)&mask){if(timer32()-t>SECOND/2)return 0;}return 1;
}
static int stop(void){
 R(IDIE)=0;R(DMAC)=0;R(GCTRL)=(R(GCTRL)&~0x20u)|0x80000006u;sync();
 if(!waitclear(GCTRL,6u))return 0;
 R(IDST)=0x737u;R(RINT)=0xffffffffu;sync();return !(R(DMAC)&0x80u)&&!(R(GCTRL)&0x20u);
}
static void failed(void){
 fault=1;active=0;slot[0].ready=slot[1].ready=0;
 if(!stop())fatal=1;
}
static int ready(uint32_t timeout){
 uint32_t t=timer32();
 do{
  if(R(STATUS)&0x200u)continue;
  if(!waitclear(CMD,1u<<31))return 0;
  R(RINT)=0xffffffffu;R(ARG)=rca;R(CMD)=0x8000014du;sync();
  uint32_t u=timer32(),irq;
  do{irq=R(RINT);if((irq&SD_RINT_ERR)||timer32()-u>SECOND/2)return 0;}while(!(irq&4u));
  uint32_t r1=R(RESP);if(r1&R1ERR)return 0;if((r1&0x1f00u)==0x900u)return 1;
 }while(timer32()-t<timeout);
 return 0;
}
static int arm(uint32_t lba,uint32_t bytes,uint32_t buffer,unsigned write){
 if(active||fault||(!write&&bytes>SD_MSC_WINDOW)||!sd_range(lba,bytes,capacity-1)||!stop()){failed();return 0;}
 count=sd_descriptors(DESC,buffer,bytes);if(!count){failed();return 0;}
 sync();R(0x40)=0x20070008u;R(0x08)=0xffffffffu;R(0x10)=512;R(0x14)=bytes;
 R(GCTRL)=(R(GCTRL)&~0x80000000u)|0x24u;sync();if(!waitclear(GCTRL,4u)){failed();return 0;}
 R(DMAC)=1u;sync();if(!waitclear(DMAC,1u)){failed();return 0;}
 R(IDST)=0x737u;R(RINT)=0xffffffffu;R(DLBA)=SD_DESC;R(IDIE)=write?1u:2u;R(DMAC)=0x82u;sync();
 if(R(DLBA)!=SD_DESC||!(R(DMAC)&0x80u)||!(R(GCTRL)&0x20u)){failed();return 0;}
 started=timer32();
 if(write)write_uncertain=1;
 R(ARG)=lba;R(CMD)=write?(bytes==512?0x80002758u:0x80003759u):0x80003352u;sync(); // CMD24, CMD25/auto CMD12, CMD18/auto CMD12
 return 1;
}
static void begin(unsigned i,uint32_t lba,uint32_t requested){
 uint32_t blocks=sd_window_blocks(capacity,lba,requested);
 if(i>1){failed();return;}
 slot[i].ready=0;slot[i].lba=lba;slot[i].blocks=blocks;
 if(arm(lba,blocks*512u,sd_slot_addr(i),0)){bank=i;active=READ_ACTIVE;}
}
void sdmedia_poll(void){
 if(fault)return;
 uint32_t now=timer32();
 if(queue.count&&now-dirty_at>=SECOND/200)sd_write_seal(&queue); // 5 ms idle coalescing
 if(active==READ_ACTIVE||active==WRITE_ACTIVE){
  unsigned write=active==WRITE_ACTIVE;
  uint32_t irq=R(RINT),ids=R(IDST);
  if((irq&SD_RINT_ERR)||(ids&SD_IDST_ERR)||now-started>(write?SD_WRITE_TIMEOUT:2u*SECOND)){failed();return;}
  uint32_t mask=write?(queue.b[queue.head].bytes==512?8u:0x4008u):0x4000u;
  if((irq&mask)!=mask||!(ids&(write?1u:2u)))return;
  sync();
  if(R(RESP)&R1ERR){failed();return;}
  for(unsigned k=0;k<count;k++)if(DESC[k].flags&(SD_OWN|SD_CES)){failed();return;}
  if(!stop()){failed();return;}
  if(write){active=WRITE_BUSY;return;}
  else{
   if(!ready(SECOND/2)){failed();return;}
   active=0;sync();slot[bank].ready=1;
  }
 }
 // Keep serving the USB endpoint while the card programs flash. CMD13
 // completion, not IDMA TX complete, is the durability boundary.
 if(active==WRITE_BUSY||active==WRITE_STATUS){
  if(now-started>SD_WRITE_TIMEOUT){failed();return;}
  if(active==WRITE_BUSY){
   if((R(STATUS)&0x200u)||(R(CMD)&(1u<<31)))return;
   R(RINT)=0xffffffffu;R(ARG)=rca;R(CMD)=0x8000014du;sync();active=WRITE_STATUS;return;
  }
  uint32_t irq=R(RINT);if(irq&SD_RINT_ERR){failed();return;}
  if(!(irq&4u))return;
  uint32_t r1=R(RESP);if(r1&R1ERR){failed();return;}
  if((r1&0x1f00u)!=0x900u){active=WRITE_BUSY;return;}
  active=0;write_uncertain=0;sync();sd_write_pop(&queue);
 }
 if(!active&&sd_write_ready(&queue)){
  sd_write_bank*b=&queue.b[queue.head];
  slot[0].ready=slot[1].ready=0;
  if(arm(b->lba,b->bytes,sd_write_addr(queue.head),1))active=WRITE_ACTIVE;
 }
}
static uint32_t crc512(const volatile uint8_t*p){
 uint32_t c=~0u;for(unsigned i=0;i<512;i++){c^=p[i];for(unsigned j=0;j<8;j++)c=(c>>1)^((0u-(c&1u))&0xedb88320u);}return ~c;
}
int sdmedia_init(uint32_t blocks,uint32_t address,uint32_t crc0,unsigned writable){
 if(blocks<32768||!address||(address&0xffffu)||
    !(MM(0x01c20060u)&0x400u)||!(MM(0x01c202c0u)&0x400u)||
    MM(0x01c20090u)!=SD_FIXED_CLOCK||MM(0x01c20028u)!=SD_PLL_PROFILE||
    R(WIDTH)!=1||R(CLKCR)!=0x10000||(R(DMAC)&0x80u)||(R(GCTRL)&0x20u))return 0;
 capacity=blocks;rca=address;allow_write=writable==1;
 if(!ready(SECOND/2)){failed();return 0;}
 begin(0,0,SD_MSC_READ_BASE);while(active)sdmedia_poll();
 if(fault||!slot[0].ready||crc512((const volatile uint8_t*)SD_MSC_BUF0)!=crc0){failed();return 0;}
 return 1;
}
unsigned sdmedia_fault(void){return fault;}
unsigned sdmedia_writing(void){return queue.count||queue.reserved||write_uncertain;}
unsigned sdmedia_fatal(void){return fatal;}
/* Never hand a pending/active card DMA bank back to USB. Each reservation
 * is published only on complete USB reception; no partial-sector writes. */
uint8_t *sdmedia_reserve(uint32_t lba,uint32_t bytes,uint32_t *available){
 *available=0;
 if(!allow_write||fault||!sd_range(lba,bytes,capacity-1))return 0;
 uint32_t addr=0;
 *available=sd_write_reserve(&queue,lba,bytes,&addr);
 return *available?(uint8_t*)(uintptr_t)addr:0;
}
void sdmedia_commit(void){sync();sd_write_commit(&queue);dirty_at=timer32();}
void sdmedia_abort(void){sd_write_abort(&queue);sd_write_seal(&queue);}
int sdmedia_flush(void){
 if(fault||fatal)return -1;
 sd_write_seal(&queue);
 return (queue.count||queue.reserved||write_uncertain)?0:1;
}
sd_shutdown_result sdmedia_shutdown(void (*progress)(void)){
 // DMA ownership must have been released by the USB caller. Discard only
 // the incomplete reservation; previously acknowledged banks stay queued.
 sdmedia_abort();
 uint32_t t=timer32();
 while(!fault&&!fatal&&(active||queue.count)){
  if(timer32()-t>=30u*SECOND){failed();break;}
  sdmedia_poll();if(progress)progress();
 }
 slot[0].ready=slot[1].ready=0;
 // A stopped controller and TRAN/READY cannot prove that a failed WRITE
 // or any dirty bank reached the card. Do not retry or report durability.
 if(fatal)return SD_SHUTDOWN_UNCERTAIN;
 if(fault||active||queue.count||queue.reserved||write_uncertain){
  fault=1;
  if(!rca||!ready(5*SECOND))return SD_SHUTDOWN_UNCERTAIN;
  return SD_SHUTDOWN_FAILED;
 }
 return SD_SHUTDOWN_DURABLE;
}
const uint8_t *sdmedia_get(uint32_t lba,uint32_t off,uint32_t remaining,uint32_t *available){
 *available=0;if(fault||lba>=capacity||off>=512||!remaining||sdmedia_flush()!=1)return 0;
 for(unsigned i=0;i<2;i++)if(sd_slot_contains(&slot[i],lba)){
  uint32_t n=sd_slot_bytes(&slot[i],lba,off,remaining);
  last_used=i;*available=n;
  uint32_t next=slot[i].lba+slot[i].blocks;
  /* Prefetch next bank only while serving a sizable command, not metadata
   * sector probes. Never overwrite the bank about to feed USB DMA. */
  if(!active&&remaining>=4096&&next<capacity&&!sd_slot_contains(&slot[i^1],next))begin(i^1,next,remaining);
  if(fault){*available=0;return 0;}
  return (const uint8_t*)(uintptr_t)(sd_slot_addr(i)+(lba-slot[i].lba)*512u+off);
 }
 if(!active)begin(last_used^1,sd_window_start(lba),remaining);
 return 0;
}
unsigned sdmedia_dma_ok(const uint8_t*p,uint32_t n){
 uint32_t a=(uint32_t)(uintptr_t)p;
 if(!n||fault)return 0;
 for(unsigned i=0;i<2;i++){
  uint32_t start=sd_slot_addr(i),size=slot[i].blocks*512u;
  if(slot[i].ready&&a>=start&&a-start<size&&n<=size-(a-start))return 1;
 }
 return 0;
}
