/* Shared USB BOT transport. RAM payload retains its existing read/write
 * backend; the separately linked CFT_SD_MSC payload defaults to read-only. */
#include "bot.h"
#include "keyhold.h"
#include "ramdisk.h"
#include "cache.h"
#include "dma_plan.h"
#include "fifo_layout.h"
#include "msc_timeout.h"
#include "lifecycle.h"
#include "led.h"
#ifdef CFT_SD_MSC
#include "sdmedia.h"
#endif
#include <stddef.h>
#define BASE 0x01c19000u
#define R8(o) (*(volatile uint8_t *)(uintptr_t)(BASE+(o)))
#define R16(o) (*(volatile uint16_t *)(uintptr_t)(BASE+(o)))
enum {POWER=0x40,INDEX=0x42,VEND=0x43,TXIRQ=0x44,RXIRQ=0x46,TXIE=0x48,RXIE=0x4a,IRQ=0x4c,IE=0x50,TXMAX=0x80,TXCSR=0x82,RXMAX=0x84,RXCSR=0x86,COUNT=0x88,TXSIZE=0x90,TXADDR=0x92,RXSIZE=0x94,RXADDR=0x96,FADDR=0x98,DMA_IE=0x500,DMA_IRQ=0x504,DMA_CFG=0x540,DMA_ADDR=0x544,DMA_LEN=0x548};
#define TXMODE 0x2000u
#define SERIAL ((volatile const char*)(RAM_CONFIG+12u))
#define R32(o) (*(volatile uint32_t *)(uintptr_t)(BASE+(o)))
#define MMIO32(a) (*(volatile uint32_t *)(uintptr_t)(a))
#define KEY_CTRL MMIO32(0x01c22800u)
#define KEY_INTC MMIO32(0x01c22804u)
#define KEY_INTS MMIO32(0x01c22808u)
#define KEY_DATA MMIO32(0x01c2280cu)
#define RTC_FEL MMIO32(0x01f00108u)
#define FEL_FLAG 0x5aa5a55au
#define WD_MODE MMIO32(0x01c20cb8u)
static bot_t bot;
static uint16_t addr; // 0..127, 256 = pending address sentinel
static uint8_t configured,halt_in,halt_out,need_reset;
static uint32_t offset;
static uint16_t mps=64;
static uint8_t state,ejected;
static uint32_t disk_blocks;
static uint8_t offline,vbus_present=1;
static uint8_t led_enabled,led_base,led_last=0xffu;
static led_state indicator;
#ifdef CFT_SD_MSC
static uint8_t exit_failed;
#endif
static uint8_t dma_active,dma_rx,disk_writable;
static uint32_t rx_at;
static uint32_t dma_bytes,dma_at;
#define EXIT_GRACE (24000000u/2u)
#define DMA_START 0x80000000u
#define DMA_CH0 1u
#define DMA_TX_CONFIG ((512u<<16)|1u) /* 512-byte packets, DRAM to EP1 IN */
#define DMA_TXCSR 0xb400u /* AUTOSET | TXMODE | DMAENAB | DMAMODE1 */
static keyhold_t keyhold;
static uint32_t old_key_ctrl,old_key_intc;
static uint8_t keys_enabled;
enum {WAIT_CBW,DATA_IN,WAIT_CLEAR,CSW,CSW_SENT,RESET_REQUIRED,DMA_IN,DMA_DRAIN,DATA_OUT,DMA_OUT};
static const uint8_t dev[]={18,1,0,2,0,0,0,64,9,0x12,1,0,3,7,1,2,3,1};
static const uint8_t qualifier[]={10,6,0,2,0,0,0,64,1,0};
static const uint8_t cfg[]={9,2,32,0,1,1,0,0x80,250,9,4,0,0,2,8,6,0x50,0,7,5,0x81,2,64,0,0,7,5,0x02,2,64,0,0};
static void barrier(void){__asm__ volatile("dsb sy":::"memory");}
static void sel(unsigned ep){R8(INDEX)=(uint8_t)ep;}
#include "dma_rx.h"
static unsigned min(unsigned a,unsigned b){return a<b?a:b;}
static unsigned val(const volatile uint8_t*p){return p[0]|((unsigned)p[1]<<8);}
static void get(unsigned ep,uint8_t*p,unsigned n){while(n--)*p++=R8(ep*4);}
static void put(unsigned ep,const uint8_t*p,unsigned n){while(n--)R8(ep*4)=*p++;}
/* A33/SUN8IW5 internal USB DMA, not the SoC-wide DMA engine.
 * Register layout and mode-1 TX sequence are corroborated by the vendor
 * sunxi_udc_dma and USBC device drivers. We own channel zero exclusively.
 * Interrupt delivery is masked at CPU; the completion latch is polled. */
static unsigned request_fel(void);
static void return_fel(void);
static void watchdog_fel(void);
#define LED_CFG MMIO32(0x01f02c00u)
#define LED_DAT MMIO32(0x01f02c10u)
static void led_show(unsigned color){
 if(!led_enabled||color==led_last)return;
 LED_DAT=led_data(LED_DAT,color);barrier();led_last=color;
}
static void led_init(unsigned enable,unsigned base){
 led_base=base;
 uint32_t c=LED_CFG,m=c&LED_MUX_MASK;
 if(!enable){if(m==LED_OUTPUTS){LED_DAT=led_data(LED_DAT,0);barrier();}return;}
 // Only claim disabled pins or known GPIO outputs, not alternate functions.
 if(m!=LED_MUX_MASK&&m!=LED_OUTPUTS)return;
 LED_DAT=led_data(LED_DAT,0);barrier();
 LED_CFG=(c&~LED_MUX_MASK)|LED_OUTPUTS;barrier();
 if((LED_CFG&LED_MUX_MASK)!=LED_OUTPUTS)return;
 led_enabled=1;indicator.at=timer32();led_show(base);
}
static void led_activity(unsigned color){if(led_enabled)indicator.activity|=color;}
static void led_poll(uint32_t now){
 if(!led_enabled||(uint32_t)(now-indicator.at)<LED_INTERVAL)return;
 unsigned writing=0,failed=0;
#ifdef CFT_SD_MSC
 writing=sdmedia_writing();failed=sdmedia_fault()||exit_failed;
#endif
 if(state==DATA_OUT||state==DMA_OUT)writing=1;
 if(state==DATA_IN||state==DMA_IN||state==DMA_DRAIN){if(bot.read_blocks)led_activity(LED_GREEN);}
 unsigned c=led_color(&indicator,now,led_base,offline,writing,failed);
 led_show(c); // the interval has already elapsed
}
static void dma_tx_pio(void){
 sel(1);
 R8(TXCSR+1)=0x24; /* leave DMAMODE set, clear DMAENAB/AUTOSET first */
 barrier();
 R8(TXCSR+1)=0x20; /* then clear DMAMODE */
 barrier();
}
static unsigned dma_stop(void){
 if(!dma_active)return 1;
 R32(DMA_CFG)=dma_rx?CFT_DMA_RX_CONFIG:DMA_TX_CONFIG;barrier(); // stop before touching FIFO
 uint32_t until=timer32();
 while(R32(DMA_CFG)&DMA_START){
  if((uint32_t)(timer32()-until)>240000u)return 0; // 10 ms max
 }
 R16(DMA_IE)&=(uint16_t)~DMA_CH0;
 R32(DMA_IRQ)=DMA_CH0;barrier();
 if(dma_rx)dma_rx_disable();else dma_tx_pio();
 dma_active=0;dma_rx=0;dma_bytes=0;
 return 1;
}
static void dma_abort(void){
 if(dma_stop())return;
 // Cannot establish channel ownership/stop. Never send more USB data.
 R8(POWER)=0;barrier();led_show(LED_YELLOW);
 // SD: the USB DMA may still own a write bank. Do not release that
 // reservation, start any further card writes or reset the hardware.
 for(;;){}
}
static unsigned dma_init(void){
 // Refuse to touch an already-running channel (including BootROM state).
 for(unsigned ch=0;ch<8;ch++)if(R32(DMA_CFG+16*ch)&DMA_START)return 0;
 R8(VEND)=1;barrier(); // A33 internal DMA + CPU FIFO share this selector
 if(!(R8(VEND)&1))return 0;
 R16(DMA_IE)&=(uint16_t)~DMA_CH0;
 R32(DMA_IRQ)=DMA_CH0;barrier();
 return !(R16(DMA_IRQ)&DMA_CH0);
}
static uint32_t media_dma_chunk(const uint8_t*p,uint32_t n){
#ifdef CFT_SD_MSC
 if(!p||!sdmedia_dma_ok(p,n))return 0;
 return dma_chunk((uint32_t)(uintptr_t)p,n,RAM_MIN_BLOCKS,mps);
#else
 return p?dma_chunk((uint32_t)(uintptr_t)p,n,disk_blocks,mps):0;
#endif
}
#ifdef CFT_SD_MSC
static void halt(unsigned ep,unsigned on);
static uint8_t *rx_bank;
static uint32_t rx_start,rx_len;
static void abort_rx_bank(void){sdmedia_abort();rx_bank=0;}
static void write_failed(void){
 abort_rx_bank();bot_write_failed(&bot,offset,0);
 if(bot.stall_out)halt(2,1);state=CSW;
}
#endif
static uint8_t *write_payload(uint32_t off,uint32_t n){
#ifdef CFT_SD_MSC
 if(!disk_writable||!bot.external_rw||!bot.write_blocks||!rx_bank||!n||off<rx_start||off-rx_start>=rx_len||n>rx_len-(off-rx_start))return 0;
 return rx_bank+(off-rx_start);
#else
 return bot_write_payload(&bot,off,n);
#endif
}
static uint32_t write_dma_chunk(const uint8_t*p,uint32_t n){
#ifdef CFT_SD_MSC
 if(!p||p!=write_payload(offset,n))return 0;
 return dma_chunk((uint32_t)(uintptr_t)p,n,RAM_MIN_BLOCKS,mps);
#else
 return p?dma_chunk((uint32_t)(uintptr_t)p,n,disk_blocks,mps):0;
#endif
}
static unsigned dma_begin(const uint8_t*p,uint32_t n,unsigned rx){
 // Validate again at the actual physical address before programming DMA.
 if(dma_active||!p||n!=(rx?write_dma_chunk(p,n):media_dma_chunk(p,n))
     ||(R32(DMA_CFG)&DMA_START))return 0;
 if(rx){
  if(!disk_writable||p!=write_payload(offset,n))return 0;
  sel(2);unsigned csr=R16(RXCSR);
  if((csr&CFT_RXCSR_ERRORS)||((csr&1u)&&R16(COUNT)!=512))return 0;
 }else{sel(1);if(R16(TXCSR)&3u)return 0;}
 uint32_t config=rx?CFT_DMA_RX_CONFIG:DMA_TX_CONFIG;
 R32(DMA_IRQ)=DMA_CH0;barrier();
 if(R16(DMA_IRQ)&DMA_CH0)return 0;
 R32(DMA_CFG)=config;
 R32(DMA_ADDR)=(uint32_t)(uintptr_t)p;
 R32(DMA_LEN)=n;
 barrier();
 if((R32(DMA_CFG)&0x07ff001fu)!=config||
    R32(DMA_ADDR)!=(uint32_t)(uintptr_t)p||R32(DMA_LEN)!=n)return 0;
 if(rx)dma_rx_enable();else{R8(TXCSR+1)=(uint8_t)(DMA_TXCSR>>8);barrier();}
 R16(DMA_IE)|=DMA_CH0;barrier();
 dma_bytes=n;dma_at=timer32();dma_active=1;dma_rx=rx;state=rx?DMA_OUT:DMA_IN;
 R32(DMA_CFG)=DMA_START|config;barrier();
 return 1;
}
static void reset_bot(void){
#ifdef CFT_SD_MSC
 abort_rx_bank();
#endif
 bot_init(&bot);bot_session(&bot,(const volatile char*)(RAM_CONFIG+40u));
#ifdef CFT_SD_MSC
 if(disk_writable)bot_medium_external_rw(&bot,disk_blocks,sdmedia_fault());else bot_medium_external(&bot,disk_blocks,sdmedia_fault());
#else
 if(disk_writable)bot_medium_rw(&bot,(uint8_t*)RAM_BASE,disk_blocks);else bot_medium(&bot,(const uint8_t*)RAM_BASE,disk_blocks);
#endif
}
static void endpoints(void){
 dma_abort();
 mps=(R8(POWER)&0x10)?512:64;
 sel(1);R16(TXMAX)=(uint16_t)mps;R8(TXSIZE)=(uint8_t)cft_fifo_size(mps);R16(TXADDR)=CFT_TX_FIFO_ADDR;
 R16(TXCSR)=TXMODE|0x48;R16(TXCSR)=TXMODE|0x48;R16(TXCSR)=TXMODE;
 sel(2);R16(RXMAX)=(uint16_t)mps;R8(RXSIZE)=(uint8_t)cft_fifo_size(mps);R16(RXADDR)=(uint16_t)cft_rx_fifo_addr(mps);
 R16(RXCSR)=0x90;R16(RXCSR)=0x90;R16(RXCSR)=0;
 // Validate the HS double-bank layout before accepting traffic.
 if(mps==512){
  unsigned ok=R8(RXSIZE)==cft_fifo_size(mps)&&R16(RXADDR)==cft_rx_fifo_addr(mps);
  sel(1);ok=ok&&R8(TXSIZE)==cft_fifo_size(mps)&&R16(TXADDR)==CFT_TX_FIFO_ADDR;
  if(!ok){return_fel();for(;;){}}
 }
 halt_in=halt_out=need_reset=0;state=WAIT_CBW;offset=0;reset_bot();sel(0);
}
static void halt(unsigned ep,unsigned on){
 sel(ep);
 if(ep==1){halt_in=on;R16(TXCSR)=TXMODE|(on?0x10:0x48);if(!on)R16(TXCSR)=TXMODE|0x48;}
 else {halt_out=on;R16(RXCSR)=on?0x20:0x90;if(!on)R16(RXCSR)=0x90;}
 sel(0);
}
static void bad(void){dma_abort();
#ifdef CFT_SD_MSC
 abort_rx_bank();
#endif
 need_reset=1;state=RESET_REQUIRED;halt(1,1);halt(2,1);}
static void reset(void){configured=0;addr=256;sel(0);R8(FADDR)=0;R16(TXCSR)=0;endpoints();}
static void ack(void){sel(0);R16(TXCSR)=0x48;}
static void stall(void){sel(0);R16(TXCSR)=0x60;}
static void reply(const uint8_t*p,unsigned n,unsigned want){sel(0);R16(TXCSR)=0x40;put(0,p,min(n,want));barrier();R16(TXCSR)=0x0a;}
static void setup(const uint8_t*p){
 unsigned t=p[0],r=p[1],v=val(p+2),i=val(p+4),n=val(p+6);
 uint8_t b[64];
 if(t==0x80&&r==6){
  if(v==0x100){reply(dev,sizeof(dev),n);return;}
  if(v==0x600){reply(qualifier,sizeof(qualifier),n);return;}
  if(v==0x200||v==0x700){
   for(unsigned k=0;k<sizeof(cfg);k++)b[k]=cfg[k];
   unsigned packet=mps;if(v==0x700){packet=mps==512?64:512;b[1]=7;}
   b[22]=b[29]=(uint8_t)packet;b[23]=b[30]=(uint8_t)(packet>>8);
   reply(b,sizeof(cfg),n);return;
  }
  if((v>>8)==3){
   if((v&255)==0){b[0]=4;b[1]=3;b[2]=9;b[3]=4;reply(b,4,n);return;}
   const char*s=(v&255)==1?CFT_USB_MANUFACTURER:(v&255)==2?CFT_USB_PRODUCT:0;
   unsigned k=0;
   if(s){while(s[k]&&k<31){b[2+2*k]=(uint8_t)s[k];b[3+2*k]=0;k++;}}
   else if((v&255)==3){for(k=0;k<19;k++){b[2+2*k]=(uint8_t)SERIAL[k];b[3+2*k]=0;}}
   if(k){b[0]=(uint8_t)(2+2*k);b[1]=3;reply(b,b[0],n);return;}
  }
 }else if(t==0&&r==5&&v<128&&!i&&!n){addr=v;ack();return;}
 else if(t==0&&r==9&&v<=1&&!i&&!n){
  configured=v;endpoints();ack();
  return;
 }
 else if(t==0x80&&r==8&&!v&&!i&&n==1){b[0]=(uint8_t)configured;reply(b,1,n);return;}
 else if((t==0x80||t==0x81||t==0x82)&&r==0&&!v&&n==2){
  b[0]=b[1]=0;
  if(t==0x82){if(i==0x81)b[0]=(uint8_t)halt_in;else if(i==2)b[0]=(uint8_t)halt_out;else if(i!=0&&i!=0x80){stall();return;}}
  reply(b,2,n);return;
 }else if(t==2&&(r==1||r==3)&&!v&&!n&&(i==0x81||i==2)){if(dma_active){bad();}halt(i==0x81?1:2,r==3);ack();return;}
 else if(t==0x81&&r==10&&!v&&!i&&n==1&&configured){b[0]=0;reply(b,1,n);return;}
 else if(t==1&&r==11&&!v&&!i&&!n&&configured){ack();return;}
 else if(t==0xa1&&r==0xfe&&!v&&!i&&n==1&&configured){b[0]=0;reply(b,1,n);return;}
 else if(t==0x21&&r==0xff&&!v&&!i&&!n&&configured){
  /* BOT reset preserves halt and data toggles; CLEAR_FEATURE clears toggle. */
  dma_abort();need_reset=0;state=WAIT_CBW;offset=0;reset_bot();
  sel(1);R16(TXCSR)=TXMODE|8|(halt_in?0x10:0);R16(TXCSR)=TXMODE|8|(halt_in?0x10:0);
  sel(2);R16(RXCSR)=0x10|(halt_out?0x20:0);R16(RXCSR)=0x10|(halt_out?0x20:0);
  ack();return;
 }
 stall(); // Unsupported requests
}
static void poll_control(void){
 unsigned irq=R8(IRQ);if(irq)R8(IRQ)=(uint8_t)irq;
 unsigned tx=R16(TXIRQ),rx=R16(RXIRQ);
 if(tx)R16(TXIRQ)=(uint16_t)tx;if(rx)R16(RXIRQ)=(uint16_t)rx;
 if(irq&0x24){reset();return;} // bus reset/disconnect only resets BOT, never the medium
 // Ordinary suspend (0x01) is not eject. Windows can selectively suspend idle disks.
 sel(0);unsigned csr=R16(TXCSR);
 if(csr&0x10){R16(TXCSR)=0x80;addr=256;csr=R16(TXCSR);}
 if(csr&4){R16(TXCSR)=0;csr=R16(TXCSR);}
 if((tx&1)&&addr<128&&!(csr&2)){R8(FADDR)=(uint8_t)addr;addr=256;}
 if(csr&1){
  unsigned n=R16(COUNT)&0x7f;
  if(n==8){uint8_t p[8];get(0,p,8);setup(p);}
  else{while(n--) (void)R8(0);stall();}
 }
}
static void received(uint32_t n){
 offset+=n;rx_at=timer32();state=DATA_OUT;
#ifdef CFT_SD_MSC
 if(sdmedia_fault()){write_failed();return;}
 if(offset-rx_start==rx_len){sdmedia_commit();rx_bank=0;}
#endif
}
static void poll_bot(void){
 if(!configured||need_reset)return;
 if(state==DMA_IN||state==DMA_DRAIN){
  if(msc_host_wait_expired(timer32(),dma_at)){bad();return;} // never replay partial data
  if(state==DMA_IN){
   if(!(R16(DMA_IRQ)&DMA_CH0))return;
   R32(DMA_IRQ)=DMA_CH0;barrier();state=DMA_DRAIN;
  }
  sel(1);if(R16(TXCSR)&3u)return; // DMA complete is not USB packet acknowledged
  uint32_t done=dma_bytes;
  if(!dma_stop()){dma_abort();bad();return;}
  if(!done||done>bot.wire-offset){bad();return;}
  offset+=done;state=DATA_IN;
 }
 if(state==DMA_OUT){
#ifdef CFT_SD_MSC
  if(sdmedia_fault()){dma_abort();write_failed();return;}
#endif
  sel(2);if((R16(RXCSR)&CFT_RXCSR_ERRORS)||msc_host_wait_expired(timer32(),dma_at)){bad();return;}
  if(!(R16(DMA_IRQ)&DMA_CH0))return;
  uint32_t done=dma_bytes;barrier();
  if(!dma_stop()){dma_abort();bad();return;}
  // Completion latch is the vendor's programmed-length completion event.
  // Never clear pending RXPKTRDY: a subsequent bank may be the next chunk.
  if(!done||!write_payload(offset,done)){bad();return;}
  received(done);
 }
 if(state==WAIT_CBW){
  if(halt_out||halt_in)return;
  sel(2);if(!(R16(RXCSR)&1))return;
  unsigned n=R16(COUNT);uint8_t c[31];
  if(n!=31){for(unsigned k=0;k<min(n,mps);k++)(void)R8(8);R16(RXCSR)=0;bad();return;}
  get(2,c,31);R16(RXCSR)=0;
#ifdef CFT_SD_MSC
  bot.unavailable=sdmedia_fault()!=0;
#endif
  if(bot_plan(&bot,c,31)){bad();return;}
  if(bot.write_blocks)led_activity(LED_RED);else if(bot.read_blocks&&bot.wire)led_activity(LED_GREEN);
  offset=0;if(bot.stall_out)halt(2,1);
  state=bot.wire?(bot.write_blocks?DATA_OUT:DATA_IN):bot.stall_in?WAIT_CLEAR:CSW;
  rx_at=timer32();
  if(state==WAIT_CLEAR)halt(1,1);
 }
 if(state==DATA_OUT){
#ifdef CFT_SD_MSC
  if(sdmedia_fault()){write_failed();return;}
#endif
  if(!disk_writable||halt_out||!bot.write_blocks||offset>bot.wire){bad();return;}
  if(offset<bot.wire){
   uint32_t room=bot.wire-offset;
#ifdef CFT_SD_MSC
   if(!rx_bank){
    rx_start=offset;
    rx_bank=sdmedia_reserve(bot.read_lba+offset/512u,min(room,CFT_DMA_MAX),&rx_len);
    // Waiting for our own SD backend is not host inactivity. The SD
    // transfer/programming deadlines are enforced separately in sdmedia_poll.
    rx_at=timer32();
    if(!rx_bank)return;
   }
   room=rx_len-(offset-rx_start);
#endif
   if(msc_host_wait_expired(timer32(),rx_at)){bad();return;}
   uint8_t*p=write_payload(offset,room);
   if(!p){bad();return;}
   uint32_t len=write_dma_chunk(p,room);
   if(len){if(!dma_begin(p,len,1))bad();return;}
   sel(2);unsigned csr=R16(RXCSR);
   if(csr&CFT_RXCSR_ERRORS){bad();return;}
   if(!(csr&1u))return;
   unsigned n=R16(COUNT);
   if(n!=min(mps,room)||!(p=write_payload(offset,n))||(n&3u)){bad();return;}
   uint32_t*w=(uint32_t*)p;
   for(unsigned k=0;k<n/4;k++)w[k]=R32(8);
   barrier();R16(RXCSR)=0;received(n);return;
  }
#ifdef CFT_SD_MSC
  if(bot.fua){
   int f=sdmedia_flush();if(f<0){write_failed();return;}if(!f)return;
  }
#endif
  barrier();state=CSW;
 }
 if(state==WAIT_CLEAR){if(halt_in)return;state=CSW;}
 if(halt_in)return;
 sel(1);if(R16(TXCSR)&1)return; // NAK/pending, keep serving endpoint zero
 if(state==DATA_IN){
  if(offset<bot.wire){
#ifdef CFT_SD_MSC
   if(bot.read_blocks){
    uint32_t avail=0;
    const uint8_t*p=sdmedia_get(bot.read_lba+offset/512u,offset&511u,bot.wire-offset,&avail);
    if(!p){
     if(sdmedia_fault()){bot_read_failed(&bot,offset);}
     return;
    }
    uint32_t len=media_dma_chunk(p,avail);
    if(len){if(R16(TXCSR)&3u)return;if(!dma_begin(p,len,0))bad();return;}
    unsigned n=min(mps,avail);
    if(!n){bad();return;}
    if(!(n&3)&&!((uintptr_t)p&3)){
     const uint32_t*w=(const uint32_t*)p;for(unsigned k=0;k<n/4;k++)R32(4)=w[k];
    }else for(unsigned k=0;k<n;k++)R8(4)=p[k];
    offset+=n;barrier();R16(TXCSR)=TXMODE|1;return;
   }
#endif
   if(mps==512){
    const uint8_t*p=bot_payload(&bot,offset,bot.wire-offset);
    uint32_t len=media_dma_chunk(p,bot.wire-offset);
    if(len){if(R16(TXCSR)&3u)return;if(!dma_begin(p,len,0))bad();return;}
   }
   unsigned n=min(mps,bot.wire-offset);
   const uint8_t*p=bot_payload(&bot,offset,n);
   if(p&&!(n&3)&&!((uintptr_t)p&3)){
    const uint32_t*w=(const uint32_t*)p;
    for(unsigned k=0;k<n/4;k++)R32(4)=w[k];
   }else for(unsigned k=0;k<n;k++)R8(4)=bot_byte(&bot,offset+k);
   offset+=n;barrier();R16(TXCSR)=TXMODE|1;return;
  }
  if(R16(TXCSR)&3u)return; // both data banks drained before CSW or stall
  if(bot.stall_in){state=WAIT_CLEAR;halt(1,1);return;}
  state=CSW;
 }
 if(state==CSW){
#ifdef CFT_SD_MSC
  if(bot.flush&&!bot.status){
   int f=sdmedia_flush();if(f<0){bot_write_failed(&bot,0,0);}else if(!f)return;
  }
  // Errors discovered after a cached WRITE completion must become visible
  // on the next command/flush, never an apparent successful card write.
  if(bot.write_blocks&&sdmedia_fault())bot_write_failed(&bot,offset,0);
#endif
  if(R16(TXCSR)&3u)return;put(1,bot.csw,13);barrier();R16(TXCSR)=TXMODE|1;state=CSW_SENT;return;}
 if(state==CSW_SENT){if(R16(TXCSR)&3u)return;if(bot.eject&&bot.status==0)ejected=1;if(bot.reset_after){need_reset=1;state=RESET_REQUIRED;}else state=WAIT_CBW;}
}
/* Only these five KEYADC flags are W1C. IRQ delivery remains masked by
 * startup code; the USB loop polls the fresh data-ready and release flags. */
static void keys_init(void){
 uint32_t flag=RTC_FEL;
 if(flag!=0&&flag!=FEL_FLAG)return; // don't overwrite another RTC boot request
 old_key_ctrl=KEY_CTRL;old_key_intc=KEY_INTC;
 KEY_CTRL=0;KEY_INTC=0;KEY_INTS=0x1fu;barrier();
 KEY_INTC=0x13u; // ADC0 data, down, up
 KEY_CTRL=0x00c00041u; // measured stock Android setting on this CINEMOOD
 barrier();
 keys_enabled=1;
}
static void disconnect_delay(void){
 uint32_t t=timer32();while((uint32_t)(timer32()-t)<2400000u){}
}
/* Volatile RAM disk: data is lost at reset. Exit requires a verified RTC
 * marker and (for SD) confirmed durable shutdown before detach. The real
 * boot0 must honor/consume this vendor FEL flag; no direct ROM jump. */
static unsigned request_fel(void){
 uint32_t flag=RTC_FEL;
 if(flag!=0&&flag!=FEL_FLAG)return 0;
 if(flag==0){RTC_FEL=FEL_FLAG;barrier();}
 if(RTC_FEL!=FEL_FLAG)return 0; // keep MSC alive; no reset when not verified
 return 1;
}
#ifdef CFT_SD_MSC
static void led_shutdown(void){led_poll(timer32());}
#endif
static void return_fel(void){
 // Do not claim a normal exit or arm the FEL marker before we know that
 // accepted SD writes have finished. A failed drain leaves the session
 // unavailable, not a silently discarded queue.
 uint32_t flag=RTC_FEL;
 if(flag!=0&&flag!=FEL_FLAG)return;
 dma_abort();
#ifdef CFT_SD_MSC
 if(sdmedia_writing())led_show(LED_RED);
 sd_shutdown_result done=sdmedia_shutdown(led_enabled?led_shutdown:0);
 rx_bank=0;
 if(done!=SD_SHUTDOWN_DURABLE){
  exit_failed=1;bot.unavailable=1;led_show(LED_YELLOW);
  if(configured&&state!=WAIT_CBW&&state!=RESET_REQUIRED)bad();
  return;
 }
#endif
 if(!request_fel())return;
 R8(POWER)=0;barrier(); // only disconnect after the confirmed drain
 watchdog_fel();
}
static void watchdog_fel(void){
 led_show(0);
 if(keys_enabled){KEY_CTRL=0;KEY_INTC=0;KEY_INTS=0x1fu;
 KEY_INTC=old_key_intc;KEY_CTRL=old_key_ctrl;barrier();}
 disconnect_delay();
 WD_MODE=1;barrier(); // same A33 watchdog operation as toolkit reboot
 for(;;){} // terminal; never continue with an uncertain reset
}
static unsigned poll_keys(void){
 if(!keys_enabled)return 0;
 unsigned flags=KEY_INTS&0x1fu,raw=KEY_DATA&0x3fu;
 if(flags){KEY_INTS=flags;barrier();}
 return (unsigned)keyhold_poll(&keyhold,flags,raw);
}
/* PMIC VBUS present, REG 00 bit 5, not a USB suspend or reset.
 * RSB address established and verified by host. Read-only PMIC transaction;
 * do not use a BootROM-forced USB PHY VBUS bit. Poll asynchronously. */
#define RSB 0x01f03400u
static void poll_vbus(uint32_t now){
 static uint32_t next,started;static uint8_t pending,absent,disabled;
 if(disabled)return; // retain last confirmed state, never infer loss from error
 if(pending){
  uint32_t status=MMIO32(RSB+0x0c);
  if(status&7){
   pending=0;next=now+2400000u;
   if((status&0x10007u)!=1){disabled=1;return;}
   if(MMIO32(RSB+0x1c)&0x20){vbus_present=1;absent=0;}
   else if(++absent>=3){vbus_present=0;absent=3;}
  }else if((uint32_t)(now-started)>2400000u)disabled=1;
  return;
 }
 if(next&&(int32_t)(now-next)<0)return;
 if(MMIO32(RSB)&0x80){disabled=1;return;}
 MMIO32(RSB+0x0c)=7;MMIO32(RSB+0x30)=0x002d0000u;MMIO32(RSB+0x10)=0;
 MMIO32(RSB+0x2c)=0x8b;barrier();MMIO32(RSB)=0x80;barrier();
 started=now;pending=1;
}
static void service_link(void){
 unsigned drained=1;
#ifdef CFT_SD_MSC
 // Seal committed banks after DMA stop. No reset or reinitialization of card.
 if(offline&&vbus_present&&!sdmedia_fault())drained=sdmedia_flush()==1;
#endif
 switch(msc_link_action(offline,vbus_present,drained)){
 case MSC_LINK_DETACH:
  R8(POWER)=0;barrier();reset();offline=1;break;
 case MSC_LINK_ATTACH:
  R8(IRQ)=0xff;R16(TXIRQ)=0xffff;R16(RXIRQ)=0xffff;
  reset();offline=0;R8(POWER)=0x60;barrier();break;
 }
}
void usb_main(void){
 disk_blocks=MMIO32(RAM_CONFIG+4);
 unsigned flags=MMIO32(RAM_CONFIG+36);
#ifdef CFT_SD_MSC
 disk_writable=(flags>>1)&1u;
 if((flags&~6u)!=1||MMIO32(RAM_CONFIG)!=SD_MSC_MAGIC||disk_blocks<32768||!cache_enable(RAM_MIN_BLOCKS)||!cache_ramdisk_nc(RAM_MIN_BLOCKS)){
  return_fel();for(;;){}
 }
 R8(POWER)=0;barrier();led_init(flags&4,LED_BLUE);
 if(!sdmedia_init(disk_blocks,MMIO32(RAM_CONFIG+8),MMIO32(RAM_CONFIG+32),disk_writable)){
  return_fel();for(;;){}
 }
#else
 disk_writable=(flags>>1)&1u;
 if((flags&~6u)!=1||MMIO32(RAM_CONFIG)!=RAM_MAGIC||!ramdisk_size_ok(disk_blocks)||MMIO32(RAM_CONFIG+8)>1||!MMIO32(RAM_CONFIG+32)||!cache_enable(disk_blocks)){
  return_fel();for(;;){}
 }
 // Re-use the verified, powered BootROM PHY. No shared register writes.
 R8(POWER)=0;barrier();led_init(flags&4,LED_WHITE);
 if(!ramdisk_init((uint8_t*)RAM_BASE,disk_blocks,MMIO32(RAM_CONFIG+8),MMIO32(RAM_CONFIG+32))){return_fel();for(;;){}}
 if(disk_writable){if(!cache_ramdisk_nc(disk_blocks)){return_fel();for(;;){}}}
 else cache_publish_ramdisk();
#endif
 if(!dma_init()){return_fel();for(;;){}}
 disconnect_delay();
 R16(TXIE)=1;R16(RXIE)=0;R8(IE)=0x27;
 R8(IRQ)=0xff;R16(TXIRQ)=0xffff;R16(RXIRQ)=0xffff;
 reset();R16(TXIE)=3;R16(RXIE)=4;
 keys_init();
 R8(POWER)=0x60;barrier(); // HS-capable, soft-connect; FS fallback at reset
 unsigned exit_pending=0;uint32_t exit_start=0;
 for(;;){
  uint32_t now=timer32();poll_vbus(now);service_link();
  if(!offline)poll_control();
#ifdef CFT_SD_MSC
  sdmedia_poll();
  // A fault is sticky; keep control/SCSI error handling available.
  // Never initiate an automatic reset of a possibly active SD controller.
#endif
  if(!offline&&(!exit_pending||state!=WAIT_CBW))poll_bot();
  if(led_enabled)led_poll(now);
#ifdef CFT_SD_MSC
  if(exit_failed)continue; // failed/uncertain drain: no reset or automatic retry
#endif
  if(!exit_pending&&(ejected||poll_keys())){exit_pending=1;exit_start=timer32();}
  // Let an outstanding BOT response finish, do not accept a new CBW.
  // Terminal escape may discard incomplete USB RX; SD shutdown drains committed banks.
  if(exit_pending&&(!configured||state==WAIT_CBW||state==RESET_REQUIRED||(uint32_t)(timer32()-exit_start)>=EXIT_GRACE)){
   return_fel();
   exit_pending=0;ejected=0; // flag unavailable; leave USB active, require another press
  }
 }
}
void *memset(void*p,int v,size_t n){uint8_t*d=p;while(n--)*d++=(uint8_t)v;return p;}
void *memcpy(void*p,const void*q,size_t n){uint8_t*d=p;const uint8_t*s=q;while(n--)*d++=*s++;return p;}
