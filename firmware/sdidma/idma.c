/* Read-only native A33 experiment. Source references: Linux sunxi-mmc,
 * sun8i-a23-a33.dtsi, A33 user manual SD/MMC. No card write or erase opcode.
 * CPU MMU and D-cache must be disabled. DMA addresses are physical DRAM.
 * All DMA destinations and descriptors are bounded, never point to SRAM/MMIO. */
#include "idma.h"
#define MM(a) (*(volatile uint32_t *)(uintptr_t)(a))
#define R(o) MM(0x01c11000u+(o))
#define CCU MM(0x01c20090u)
#define PLL MM(0x01c20028u)
#define GCTRL 0x00u
#define CLKCR 0x04u
#define WIDTH 0x0cu
#define CMD 0x18u
#define ARG 0x1cu
#define RESP 0x20u
#define RINT 0x38u
#define STATUS 0x3cu
#define DMAC 0x80u
#define DLBA 0x84u
#define IDST 0x88u
#define IDIE 0x8cu
#define R1ERR 0xfdffe008u
#define COMMAND_DONE 4u
#define AUTO_DONE 0x4000u
#define DATA_OVER 8u
#define DATA_BUSY 0x200u
#define SECOND 24000000u
#define OUT ((volatile struct sd_result *)(uintptr_t)SD_RESULT_ADDR)
#define CFG ((volatile uint32_t *)(uintptr_t)SD_CONFIG_ADDR)
#define DESC ((volatile struct sd_desc *)(uintptr_t)SD_DESC)
/* Status: 0 OK, 21 preflight, 22 clock, 23 command, 24 R1, 25 FIFO/PIO,
 * 26 data IRQ, 27 IDMA error/timeout, 28 descriptor, 29 data compare,
 * 30 unsupported HS, 31 recovery/cleanup, 32 reserved (old phase scan). */
static inline void sync(void){__asm__ volatile("dsb sy":::"memory");}
static inline uint32_t tick(void){uint32_t l,h;__asm__ volatile("isb\n mrrc p15,0,%0,%1,c14":"=r"(l),"=r"(h)::"memory");return l;}
static inline uint32_t sctlr(void){uint32_t x;__asm__ volatile("mrc p15,0,%0,c1,c0,0":"=r"(x));return x;}
static int waitclear(unsigned a,uint32_t mask){uint32_t t=tick();while(R(a)&mask){if(tick()-t>SECOND/2)return 0;}return 1;}
/* WAIT_PRE_OVER is appropriate for normal clock changes. After an
 * aborted receive the data path can be stuck waiting for completion;
 * only in that case, after confirmed DMA/FIFO shutdown, omit that bit.
 * Every clock update still has a bounded START wait and error check. */
static int clock_update(int aborting){if(!waitclear(CMD,1u<<31))return 0;R(RINT)=0xffffffffu;R(CMD)=aborting?0x80200000u:0x80202000u;sync();if(!waitclear(CMD,1u<<31))return 0;uint32_t irq=R(RINT);R(RINT)=irq;return !(irq&SD_RINT_ERR);}
static int clock_set_mode(uint32_t c,int aborting){
 if(!waitclear(CMD,1u<<31))return 0;
 R(CLKCR)=0;if(!clock_update(aborting))return 0;
 CCU=c;sync();if(CCU!=c)return 0;
 R(CLKCR)=0x10000;if(!clock_update(aborting))return 0;
 OUT->clock=CCU;return (R(CLKCR)&0x300ffu)==0x10000u;
}
static int clock_set(uint32_t c){return clock_set_mode(c,0);}
static unsigned command(unsigned cmd,uint32_t arg,uint32_t flags){
 OUT->lastcmd=cmd;if(!waitclear(CMD,1u<<31))return 23;R(RINT)=0xffffffffu;R(ARG)=arg;R(CMD)=0x80000140u|flags|cmd;sync();
 uint32_t t=tick(),irq;
 do {irq=R(RINT);if((irq&SD_RINT_ERR)||tick()-t>SECOND/2){OUT->rint=irq;return 23;}}while(!(irq&COMMAND_DONE));
 OUT->rint=irq;OUT->r1=R(RESP);if(OUT->r1&R1ERR)return 24;return 0;
}
static unsigned card_ready(uint32_t rca){
 uint32_t start=tick();do{if(R(STATUS)&DATA_BUSY){continue;}unsigned e=command(13,rca,0);if(e)return e;if((OUT->r1&0x1f00u)==0x900u)return 0;}while(tick()-start<SECOND/2);return 24;
}
static unsigned pio(unsigned cmd,uint32_t arg,volatile uint32_t *dst,uint32_t n){
 R(GCTRL)=(R(GCTRL)&~0x20u)|0x80000000u;R(0x10)=n;R(0x14)=n;
 unsigned e=command(cmd,arg,0x2200u);if(e)return e;
 uint32_t t=tick();for(unsigned i=0;i<n/4;){uint32_t irq=R(RINT);if(irq&SD_RINT_ERR){OUT->rint=irq;return 26;}if(tick()-t>SECOND/2)return 25;if(!(R(STATUS)&4u))dst[i++]=R(0x200);}
 do{uint32_t irq=R(RINT);OUT->rint=irq;if(irq&SD_RINT_ERR)return 26;if(irq&DATA_OVER){sync();return 0;}}while(tick()-t<SECOND/2);return 25;
}
static int dma_off(void){
 R(IDIE)=0;R(DMAC)=0;R(GCTRL)=(R(GCTRL)&~0x20u)|0x80000006u;sync();
 if(!waitclear(GCTRL,6u))return 0;
 R(IDST)=0x737u;R(RINT)=0xffffffffu;sync();return !(R(DMAC)&0x80u)&&!(R(GCTRL)&0x20u);
}
static unsigned idma(uint32_t rca,uint32_t last,uint32_t lba,uint32_t dst,uint32_t n){
 if(!sd_range(lba,n,last)||!sd_buffer(dst,n))return 21;
 OUT->lastcmd=18;OUT->rint=OUT->idst=OUT->r1=OUT->desc=0;
 if(!dma_off())return 31;
 unsigned count=sd_descriptors(DESC,dst,n);if(!count)return 21;
 sync();R(0x40)=0x20070008u;R(0x08)=0xffffffffu;R(0x10)=512;R(0x14)=n;
 R(GCTRL)=(R(GCTRL)&~0x80000000u)|0x24u;sync();if(!waitclear(GCTRL,4u))return 31;
 R(DMAC)=1u;sync();if(!waitclear(DMAC,1u))return 31;
 R(IDST)=0x737u;R(RINT)=0xffffffffu;R(DLBA)=SD_DESC;R(IDIE)=2u;R(DMAC)=0x82u;sync();
 if(R(DLBA)!=SD_DESC||!(R(DMAC)&0x80u)||!(R(GCTRL)&0x20u))return 31;
 R(ARG)=lba;R(CMD)=0x80003352u;sync();
 uint32_t t=tick(),irq=0,ids=0;unsigned e=0;
 do{irq=R(RINT);ids=R(IDST);if(irq&SD_RINT_ERR){e=26;break;}if(ids&SD_IDST_ERR){e=27;break;}if(tick()-t>SECOND*2){e=27;break;}}while(!(irq&AUTO_DONE)||!(ids&2u));
 OUT->rint=irq;OUT->idst=ids;OUT->r1=R(RESP);sync();
 if(!e&&(OUT->r1&R1ERR))e=24;
 for(unsigned k=0;k<count;k++){uint32_t v=DESC[k].flags;if(v&(SD_OWN|SD_CES)){OUT->desc=v;if(!e)e=28;break;}}
 if(!dma_off())return 31;
 if(e)return e;
 /* CMD13 is a separate read-only command; preserve transfer diagnostics. */
 uint32_t r1=OUT->r1;unsigned ready=card_ready(rca);if(ready)return ready;
 OUT->lastcmd=18;OUT->rint=irq;OUT->idst=ids;OUT->r1=r1;return 0;
}
/* DMA/FIFO shutdown must have been confirmed by the caller. Re-establish
 * the conservative, hardware-tested clock BEFORE any card commands.
 * No retry of a failed read and no exhaustive phase scan. */
static int recover(uint32_t rca,int aborting){
 OUT->recovery=2;
 if(!clock_set_mode(SD_REF_CLOCK,aborting))return 0;
 OUT->recovery=3;
 unsigned e=command(13,rca,0);
 if(!e&&(OUT->r1&0x1f00u)==0x900u&&!(R(STATUS)&DATA_BUSY)){
  OUT->recovery=6;return 1;
 }
 /* CMD12 STOP_ABORT: only for an interrupted transfer or a card that
  * still reports the sending/receiving state. Then confirm TRAN/READY. */
 unsigned state=(OUT->r1>>9)&15u;
 if(aborting&&(e||state==5u||state==6u)){
  OUT->recovery=4;e=command(12,0,0x4000u);if(e)return 0;
 }
 OUT->recovery=5;if(card_ready(rca))return 0;
 OUT->recovery=6;return 1;
}
static void fill(uint32_t a,unsigned n,uint32_t value){volatile uint32_t*p=(volatile uint32_t*)(uintptr_t)a;for(unsigned i=0;i<n/4;i++)p[i]=value;sync();}
static int equal(uint32_t a,uint32_t b,unsigned n){volatile const uint32_t*p=(const uint32_t*)(uintptr_t)a,*q=(const uint32_t*)(uintptr_t)b;for(unsigned i=0;i<n/4;i++)if(p[i]!=q[i])return 0;return 1;}
static void guard(uint32_t a,unsigned n,uint32_t v){fill(a-SD_GUARD,SD_GUARD,v);fill(a+n,SD_GUARD,v);}
static int guarded(uint32_t a,unsigned n,uint32_t v){volatile uint32_t*p=(volatile uint32_t*)(uintptr_t)(a-SD_GUARD),*q=(volatile uint32_t*)(uintptr_t)(a+n);for(unsigned i=0;i<SD_GUARD/4;i++)if(p[i]!=v||q[i]!=v)return 0;return 1;}
static uint32_t crc(uint32_t address,unsigned size){
 /* 16-entry nibble table, standard reflected CRC32, outside timed region. */
 static const uint32_t table[16]={0,0x1db71064,0x3b6e20c8,0x26d930ac,0x76dc4190,0x6b6b51f4,0x4db26158,0x5005713c,0xedb88320,0xf00f9344,0xd6d6a3e8,0xcb61b38c,0x9b64c2b0,0x86d3d2d4,0xa00ae278,0xbdbdf21c};
 volatile const uint32_t*p=(const uint32_t*)(uintptr_t)address;uint32_t c=~0u;for(unsigned i=0;i<size/4;i++){c^=p[i];for(unsigned j=0;j<8;j++)c=(c>>4)^table[c&15u];}return ~c;
}
static unsigned read_pass(uint32_t rca,uint32_t last,uint32_t base,volatile uint32_t *ticks,volatile uint32_t *done){
 uint32_t t=tick();for(unsigned off=0;off<SD_TEST_BYTES;off+=SD_CHUNK){
  OUT->fail_lba=off/512;unsigned e=idma(rca,last,off/512,base+off,SD_CHUNK);if(e)return e;*done=off+SD_CHUNK;
 }*ticks=tick()-t;OUT->fail_lba=0;return 0;
}
void sd_main(void){
 uint32_t s=sctlr(),rca=CFG[1],last=CFG[2],mode=CFG[3];unsigned e=21;OUT->stage=1;OUT->pll=PLL;OUT->width=R(WIDTH);
 if(CFG[0]!=SD_CFG_MAGIC||mode>1||!rca||(rca&0xffffu)||last<SD_TEST_BYTES/512-1||(s&0x1005u)||PLL!=SD_PLL_PROFILE||R(WIDTH)!=1||R(CLKCR)!=0x10000||CCU!=0x8002000eu)goto finish;
 OUT->stage=2;if(!clock_set(SD_REF_CLOCK)){e=22;goto cleanup;}
 e=card_ready(rca);if(e)goto cleanup;
 /* Independent PIO reference, no throughput measurement at 24 MHz. */
 OUT->stage=3;for(unsigned i=0;i<SD_REF_BYTES/512;i++){e=pio(17,i,(volatile uint32_t*)(uintptr_t)(SD_REF+i*512),512);if(e)goto cleanup;}
 OUT->refcrc=crc(SD_REF,512);
 OUT->stage=4;fill(SD_A,SD_REF_BYTES,0xa55ac33cu);guard(SD_A,SD_REF_BYTES,0x13572468u);
 e=idma(rca,last,0,SD_A,SD_REF_BYTES);if(e)goto cleanup;
 if(!equal(SD_REF,SD_A,SD_REF_BYTES)||!guarded(SD_A,SD_REF_BYTES,0x13572468u)){e=29;goto cleanup;}
 /* CMD6 check/switch function group 1 High Speed, 64 byte status.
  * CMD6 changes volatile card timing; no block writes. */
 OUT->stage=5;uint32_t status[16];e=pio(6,0x00fffff1u,status,64);if(e)goto cleanup;
 for(unsigned i=0;i<64;i++)OUT->check[i]=((uint8_t*)status)[i];
 if(!(OUT->check[13]&2u)){e=30;goto cleanup;}
 e=pio(6,0x80fffff1u,status,64);if(e)goto cleanup;
 for(unsigned i=0;i<64;i++)OUT->sw[i]=((uint8_t*)status)[i];
 if((OUT->sw[16]&15u)!=1){e=30;goto cleanup;}OUT->hs=1;
 OUT->stage=6;
 /* Both physical cards passed sample phase 3, output phase 3.
  * Do not change to other phases, even if this first test fails. */
 OUT->phase=SD_SAMPLE_PHASE;
 if(!clock_set(SD_FIXED_CLOCK)){e=22;goto cleanup;}
 fill(SD_A,SD_REF_BYTES,0x5a5a0000u|SD_SAMPLE_PHASE);guard(SD_A,SD_REF_BYTES,0x13572468u);
 e=idma(rca,last,0,SD_A,SD_REF_BYTES);
 if(!e&&(!guarded(SD_A,SD_REF_BYTES,0x13572468u)||!equal(SD_REF,SD_A,SD_REF_BYTES)))e=29;
 volatile struct sd_trial*t=&OUT->trial[SD_SAMPLE_PHASE];t->clock=SD_FIXED_CLOCK;t->status=e;t->rint=OUT->rint;t->idst=OUT->idst;t->r1=OUT->r1;t->desc=OUT->desc;OUT->tries=1;
 if(e)goto cleanup;
 OUT->mask=1u<<SD_SAMPLE_PHASE;
 /* The terminal MSC path needs the confirmed card left at 50 MHz.
  * idma() has already disabled DMA, checked the descriptors and CMD13;
  * the independent PIO reference and guards matched. No long benchmark. */
 if(mode==1){
  OUT->crc0=crc(SD_A,512);OUT->crc16=crc(SD_A+16*512,512);
  if(CCU!=SD_FIXED_CLOCK||R(WIDTH)!=1||R(CLKCR)!=0x10000||(R(DMAC)&0x80)||(R(GCTRL)&0x20)||(R(STATUS)&DATA_BUSY)){e=31;goto cleanup;}
  OUT->handoff=1;OUT->cleanup=1;e=0;goto finish;
 }
 OUT->stage=7;
 fill(SD_A,SD_TEST_BYTES,0x1234abcdu);fill(SD_B,SD_TEST_BYTES,0xfedc5678u);guard(SD_A,SD_TEST_BYTES,0x13572468u);guard(SD_B,SD_TEST_BYTES,0x86427531u);
 e=read_pass(rca,last,SD_A,&OUT->ticks1,&OUT->done1);if(e)goto cleanup;
 OUT->stage=8;e=read_pass(rca,last,SD_B,&OUT->ticks2,&OUT->done2);if(e)goto cleanup;
 OUT->stage=9;if(!equal(SD_A,SD_B,SD_TEST_BYTES)||!equal(SD_A,SD_REF,SD_REF_BYTES)||!guarded(SD_A,SD_TEST_BYTES,0x13572468u)||!guarded(SD_B,SD_TEST_BYTES,0x86427531u)){e=29;goto cleanup;}
 OUT->crc0=crc(SD_A,512);OUT->crc16=crc(SD_A+16*512,512);OUT->crc2048=crc(SD_A+2048*512,512);OUT->crc=crc(SD_A,SD_TEST_BYTES);OUT->bytes=SD_TEST_BYTES;e=0;
 cleanup:
 /* Keep the native diagnostics from the failed stage; host will restore
  * the original GPIO/CCU gates. Stop DMA before returning to FEL. */
 {uint32_t irq=OUT->rint,ids=OUT->idst,r1=OUT->r1,cmd=OUT->lastcmd,c=OUT->clock;
  OUT->recovery=1;
  int safe=0;int stopped=dma_off();
  OUT->lastcmd=0;OUT->rint=0;OUT->r1=0;
  if(stopped&&e!=31){
   /* Use abort clock update only after a potentially interrupted
    * command/receive. If the state is uncertain, fail closed. */
   int aborting=e&&e!=29&&e!=30&&OUT->stage>=3;
   safe=recover(rca,aborting);
  }
  OUT->rec_clock=CCU;OUT->rec_cmd=OUT->lastcmd;OUT->rec_irq=OUT->rint;OUT->rec_r1=OUT->r1;OUT->rec_status=R(STATUS);
  if(safe&&(OUT->rec_status&DATA_BUSY)){safe=0;OUT->recovery=5;}
  OUT->cleanup=safe?1u:0u;OUT->rint=irq;OUT->idst=ids;OUT->r1=r1;OUT->lastcmd=cmd;OUT->clock=c;
  if(!safe){OUT->bytes=0;if(!e)e=31;}}

 finish: OUT->status=e;sync();OUT->magic=SD_MAGIC;sync();
}
