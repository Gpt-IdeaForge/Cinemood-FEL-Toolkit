/* Read-only A33 MMC2 backend for MSC. Register sequence matches the
 * hardware-tested 0.6.1 CMD18 IDMA diagnostic. Normal NC DMA buffers.
 * At most one SD DMA and one USB DMA; the receiving bank is never exposed. */
#include "sdmedia.h"
#include "cache.h"
#define MM(a) (*(volatile uint32_t *)(uintptr_t)(a))
#define R(o) MM(0x01c11000u+(o))
enum {GCTRL=0,CLKCR=4,WIDTH=0xc,CMD=0x18,ARG=0x1c,RESP=0x20,RINT=0x38,STATUS=0x3c,DMAC=0x80,DLBA=0x84,IDST=0x88,IDIE=0x8c};
#define DESC ((volatile struct sd_desc *)(uintptr_t)SD_DESC)
#define R1ERR 0xfdffe008u
#define SECOND 24000000u
static sd_slot slot[2];
static uint32_t capacity,rca,started;
static unsigned active,bank,count,last_used,fault,fatal;
static inline void sync(void){__asm__ volatile("dsb sy":::"memory");}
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
static int ready(void){
 uint32_t t=timer32();
 do{
  if(R(STATUS)&0x200u)continue;
  if(!waitclear(CMD,1u<<31))return 0;
  R(RINT)=0xffffffffu;R(ARG)=rca;R(CMD)=0x8000014du;sync();
  uint32_t u=timer32(),irq;
  do{irq=R(RINT);if((irq&SD_RINT_ERR)||timer32()-u>SECOND/2)return 0;}while(!(irq&4u));
  uint32_t r1=R(RESP);if(r1&R1ERR)return 0;if((r1&0x1f00u)==0x900u)return 1;
 }while(timer32()-t<SECOND/2);
 return 0;
}
static void begin(unsigned i,uint32_t lba){
 uint32_t blocks=sd_window_blocks(capacity,lba),bytes=blocks*512u;
 if(active||fault||!blocks||i>1||!sd_range(lba,bytes,capacity-1)||!stop()){failed();return;}
 slot[i].ready=0;slot[i].lba=lba;slot[i].blocks=blocks;
 count=sd_descriptors(DESC,sd_slot_addr(i),bytes);if(!count){failed();return;}
 sync();R(0x40)=0x20070008u;R(0x08)=0xffffffffu;R(0x10)=512;R(0x14)=bytes;
 R(GCTRL)=(R(GCTRL)&~0x80000000u)|0x24u;sync();if(!waitclear(GCTRL,4u)){failed();return;}
 R(DMAC)=1u;sync();if(!waitclear(DMAC,1u)){failed();return;}
 R(IDST)=0x737u;R(RINT)=0xffffffffu;R(DLBA)=SD_DESC;R(IDIE)=2u;R(DMAC)=0x82u;sync();
 if(R(DLBA)!=SD_DESC||!(R(DMAC)&0x80u)||!(R(GCTRL)&0x20u)){failed();return;}
 bank=i;started=timer32();active=1;
 R(ARG)=lba;R(CMD)=0x80003352u;sync(); // CMD18 auto CMD12; never CMD24/25
}
void sdmedia_poll(void){
 if(!active)return;
 uint32_t irq=R(RINT),ids=R(IDST);
 if((irq&SD_RINT_ERR)||(ids&SD_IDST_ERR)||timer32()-started>2*SECOND){failed();return;}
 if(!(irq&0x4000u)||!(ids&2u))return;
 sync();
 if(R(RESP)&R1ERR){failed();return;}
 for(unsigned k=0;k<count;k++)if(DESC[k].flags&(SD_OWN|SD_CES)){failed();return;}
 if(!stop()||!ready()){failed();return;}
 active=0;sync();slot[bank].ready=1;
}
static uint32_t crc512(const volatile uint8_t*p){
 uint32_t c=~0u;for(unsigned i=0;i<512;i++){c^=p[i];for(unsigned j=0;j<8;j++)c=(c>>1)^((0u-(c&1u))&0xedb88320u);}return ~c;
}
int sdmedia_init(uint32_t blocks,uint32_t address,uint32_t crc0){
 if(blocks<32768||!address||(address&0xffffu)||
    !(MM(0x01c20060u)&0x400u)||!(MM(0x01c202c0u)&0x400u)||
    MM(0x01c20090u)!=SD_FIXED_CLOCK||MM(0x01c20028u)!=SD_PLL_PROFILE||
    R(WIDTH)!=1||R(CLKCR)!=0x10000||(R(DMAC)&0x80u)||(R(GCTRL)&0x20u))return 0;
 capacity=blocks;rca=address;
 if(!ready())return 0;
 begin(0,0);while(active)sdmedia_poll();
 if(fault||!slot[0].ready||crc512((const volatile uint8_t*)SD_MSC_BUF0)!=crc0){failed();return 0;}
 return 1;
}
unsigned sdmedia_fault(void){return fault;}
unsigned sdmedia_fatal(void){return fatal;}
void sdmedia_shutdown(void){
 /* Watchdog return is terminal. If a read is running, prevent further DMA;
  * no card programming/erase and no read retry. SD remains read-only. */
 while(active)sdmedia_poll(); // finish or bounded timeout, never retry
 slot[0].ready=slot[1].ready=0;
}
const uint8_t *sdmedia_get(uint32_t lba,uint32_t off,uint32_t remaining,uint32_t *available){
 *available=0;if(fault||lba>=capacity||off>=512||!remaining)return 0;
 for(unsigned i=0;i<2;i++)if(sd_slot_contains(&slot[i],lba)){
  uint32_t n=sd_slot_bytes(&slot[i],lba,off,remaining);
  last_used=i;*available=n;
  uint32_t next=slot[i].lba+slot[i].blocks;
  /* Prefetch next bank only while serving a sizable command, not metadata
   * sector probes. Never overwrite the bank about to feed USB DMA. */
  if(!active&&remaining>=4096&&next<capacity&&!sd_slot_contains(&slot[i^1],next))begin(i^1,next);
  if(fault){*available=0;return 0;}
  return (const uint8_t*)(uintptr_t)(sd_slot_addr(i)+(lba-slot[i].lba)*512u+off);
 }
 if(!active)begin(last_used^1,sd_window_start(lba));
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
