/* Private USB Bulk benchmark, no SD, BOT or disk. Derived from v0.5.2 USB0. */
#include "../usbtest/keyhold.h"
#include "../usbtest/ramdisk.h"
#include "../usbtest/cache.h"
#include "stream.h"
#include "../usbtest/fifo_layout.h"
#include "osdesc.h"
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
static unsigned configured,addr,halt_in,halt_out,mps=64,state,mode,dpb;
static uint32_t total,offset,pio_bytes,dma_done,dma_count,mismatches,started,elapsed,errcode;
static const uint8_t *ep0_ptr;
static unsigned ep0_left,ep0_zlp,ep0_active;
static uint8_t ep0_buf[64];
static unsigned dma_active,dma_rx;
#define CFT_RX_BASE (RAM_BASE+2u*CFT_BUFFER)
#define CFT_GUARD 512u
#define CFT_GUARD_WORD 0x6ab93c5du
static uint32_t dma_bytes,dma_at;
#define DMA_START 0x80000000u
#define DMA_CH0 1u
#define DMA_TX_CONFIG ((512u<<16)|1u) /* 512-byte packets, DRAM to EP1 IN */
#define DMA_TXCSR 0xb400u /* AUTOSET | TXMODE | DMAENAB | DMAMODE1 */
static keyhold_t keyhold;
static uint32_t old_key_ctrl,old_key_intc;
static unsigned keys_enabled;
static void barrier(void){__asm__ volatile("dsb sy":::"memory");}
static void sel(unsigned ep){R8(INDEX)=(uint8_t)ep;}
#include "../usbtest/dma_rx.h"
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
static void dma_tx_pio(void){
 sel(1);
 R8(TXCSR+1)=0x24; /* leave DMAMODE set, clear DMAENAB/AUTOSET first */
 barrier();
 R8(TXCSR+1)=0x20; /* then clear DMAMODE */
 barrier();
}
static unsigned dma_stop(void){
 if(!dma_active)return 1;
 R32(DMA_CFG)=dma_rx?CFT_DMA_RX_CONFIG:DMA_TX_CONFIG;barrier(); // clear START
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
 R8(POWER)=0;barrier();
 if(request_fel())return_fel();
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
static unsigned dma_begin(const uint8_t*p,uint32_t n,unsigned rx){
 // Validate again at the actual physical address before programming DMA.
 if(dma_active||!p||(uintptr_t)p!=(rx?CFT_RX_BASE:RAM_BASE)||n!=CFT_BUFFER||mps!=512
     ||(R32(DMA_CFG)&DMA_START))return 0;
 if(rx){
  sel(2);unsigned csr=R16(RXCSR);
  if((csr&CFT_RXCSR_ERRORS)||((csr&1u)&&R16(COUNT)!=512))return 0;
  cache_rx_range(CFT_RX_BASE,CFT_BUFFER,1);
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
 dma_bytes=n;dma_at=timer32();dma_active=1;dma_rx=rx;state=2;
 R32(DMA_CFG)=DMA_START|config;barrier();
 return 1;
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
/* Volatile benchmark, hence no persistent writes to finish. Only after a physical
 * long press and verified RTC marker do we detach and reset. The real
 * boot0 must honor/consume this vendor FEL flag; no direct ROM jump. */
static unsigned request_fel(void){
 uint32_t flag=RTC_FEL;
 if(flag!=0&&flag!=FEL_FLAG)return 0;
 if(flag==0){RTC_FEL=FEL_FLAG;barrier();}
 if(RTC_FEL!=FEL_FLAG)return 0; // keep MSC alive; no reset when not verified
 return 1;
}
static void return_fel(void){
 R8(POWER)=0;barrier(); // disconnect device USB pull-up
 (void)dma_stop(); // terminal reset even if controller will not stop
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
static unsigned vbus_lost(void){
 static uint32_t next,started;static unsigned pending,absent,disabled,seen=1; /* host validated VBUS before handoff */
 uint32_t now=timer32();
 if(disabled)return 0;
 if(pending){
  uint32_t status=MMIO32(RSB+0x0c);
  if(status&7){
   pending=0;next=now+2400000u;
   if((status&0x10007u)!=1){disabled=1;return 0;}
   if(MMIO32(RSB+0x1c)&0x20){seen=1;absent=0;}
   else if(seen&&++absent>=3)return 1;
  }else if((uint32_t)(now-started)>2400000u)disabled=1;
  return 0;
 }
 if(next&&(int32_t)(now-next)<0)return 0;
 if(MMIO32(RSB)&0x80){disabled=1;return 0;}
 MMIO32(RSB+0x0c)=7;MMIO32(RSB+0x30)=0x002d0000u;MMIO32(RSB+0x10)=0;
 MMIO32(RSB+0x2c)=0x8b;barrier();MMIO32(RSB)=0x80;barrier();
 started=now;pending=1;return 0;
}
/* Private test VID/PID 1209:0002, never use in distributed hardware. */
static const uint8_t dev[]={18,1,0,2,0,0,0,64,9,0x12,2,0,5,5,1,2,3,1};
static const uint8_t qualifier[]={10,6,0,2,0,0,0,64,1,0};
static const uint8_t cfg[]={9,2,32,0,1,1,0,0x80,250,9,4,0,0,2,0xff,0x51,0x01,0,7,5,0x81,2,64,0,0,7,5,0x02,2,64,0,0};
static void endpoints(void){
 dma_abort();mps=(R8(POWER)&0x10)?512:64;
 unsigned double_hs=mps==512;
 sel(1);R16(TXMAX)=(uint16_t)mps;R8(TXSIZE)=(uint8_t)cft_fifo_size(mps);R16(TXADDR)=CFT_TX_FIFO_ADDR;
 R16(TXCSR)=TXMODE|0x48;R16(TXCSR)=TXMODE|0x48;R16(TXCSR)=TXMODE;
 // EP1 double: 512..1535, EP2 at 1536 (8-byte addressing).
 sel(2);R16(RXMAX)=(uint16_t)mps;R8(RXSIZE)=(uint8_t)cft_fifo_size(mps);R16(RXADDR)=(uint16_t)cft_rx_fifo_addr(mps);
 R16(RXCSR)=0x90;R16(RXCSR)=0x90;R16(RXCSR)=0;
 halt_in=halt_out=0;state=0;total=offset=pio_bytes=dma_done=dma_count=mismatches=elapsed=errcode=0;
 if(double_hs){sel(1);if(R8(TXSIZE)!=0x16||R16(TXADDR)!=64)errcode=4;
 sel(2);if(R8(RXSIZE)!=0x16||R16(RXADDR)!=192)errcode=4;}
 sel(0);
}
static void reset(void){configured=0;addr=256;ep0_active=0;sel(0);R8(FADDR)=0;R16(TXCSR)=0;endpoints();}
static void ack(void){sel(0);ep0_active=0;R16(TXCSR)=0x48;}
static void stall(void){sel(0);ep0_active=0;R16(TXCSR)=0x60;}
/* Control IN multi-packet transfer (extended properties >64 bytes). */
static void ep0_next(void){
 unsigned n=min(64,ep0_left);
 if(n){put(0,ep0_ptr,n);ep0_ptr+=n;ep0_left-=n;}
 else ep0_zlp=0;
 unsigned last=!ep0_left&&!ep0_zlp;
 barrier();R16(TXCSR)=last?0x0a:0x02;
 if(last)ep0_active=0;
}
static void reply(const uint8_t*p,unsigned n,unsigned want){
 sel(0);ep0_ptr=p;ep0_left=min(n,want);ep0_zlp=(ep0_left<want&&!(ep0_left&63u)&&ep0_left!=0);
 ep0_active=1;R16(TXCSR)=0x40;ep0_next();
}
static void le32(uint8_t*p,uint32_t v){for(unsigned j=0;j<4;j++){p[j]=(uint8_t)v;v>>=8;}}
static void status_reply(unsigned n){
 uint32_t values[]={CFT_MAGIC,state,mode,mps,dpb,offset,pio_bytes,dma_done,dma_count,mismatches,elapsed,errcode,total};
 for(unsigned k=0;k<sizeof(values)/4;k++)le32(ep0_buf+4*k,values[k]);
 reply(ep0_buf,sizeof(values),n);
}
static void halt(unsigned ep,unsigned on){
 sel(ep);
 if(ep==1){halt_in=on;R16(TXCSR)=TXMODE|(on?0x10:0x48);}
 else{halt_out=on;R16(RXCSR)=on?0x20:0x90;}
 sel(0);
}
static void fail(unsigned code){
 dma_abort();state=5;errcode=code;elapsed=timer32()-started;halt(1,1);halt(2,1);
}
static void setup(const uint8_t*p){
 unsigned t=p[0],r=p[1],v=val(p+2),i=val(p+4),n=val(p+6);
 uint8_t *b=ep0_buf;
 if(t==0x80&&r==6){
  if(v==0x100){reply(dev,sizeof(dev),n);return;}
  if(v==0x600){reply(qualifier,sizeof(qualifier),n);return;}
  if(v==0x200||v==0x700){
   for(unsigned k=0;k<sizeof(cfg);k++)b[k]=cfg[k];
   unsigned packet=mps;if(v==0x700){packet=mps==512?64:512;b[1]=7;}
   b[22]=b[29]=(uint8_t)packet;b[23]=b[30]=(uint8_t)(packet>>8);
   reply(b,sizeof(cfg),n);return;
  }
  if(v==0x3ee){reply(ms_string,sizeof(ms_string),n);return;}
  if((v>>8)==3){
   if((v&255)==0){b[0]=4;b[1]=3;b[2]=9;b[3]=4;reply(b,4,n);return;}
   const char*s=(v&255)==1?"IdeaForge":(v&255)==2?"Cinemood USB Bulk":0;
   unsigned k=0;if(s){while(s[k]&&k<31){b[2+2*k]=(uint8_t)s[k];b[3+2*k]=0;k++;}}
   else if((v&255)==3){for(k=0;k<19;k++){b[2+2*k]=(uint8_t)SERIAL[k];b[3+2*k]=0;}}
   if(k){b[0]=(uint8_t)(2+2*k);b[1]=3;reply(b,b[0],n);return;}
  }
 }else if(r==0xa5&&(t==0xc0||t==0xc1)&&v==0){
  if(i==4){reply(ms_compat,sizeof(ms_compat),n);return;}
  if(i==5){reply(ms_props,sizeof(ms_props),n);return;}
 }else if(t==0&&r==5&&v<128&&!i&&!n){addr=v;ack();return;}
 else if(t==0&&r==9&&v<=1&&!i&&!n){configured=v;endpoints();ack();return;}
 else if(t==0x80&&r==8&&!v&&!i&&n==1){b[0]=(uint8_t)configured;reply(b,1,n);return;}
 else if((t==0x80||t==0x81||t==0x82)&&r==0&&!v&&n==2){
  b[0]=b[1]=0;if(t==0x82){if(i==0x81)b[0]=(uint8_t)halt_in;else if(i==2)b[0]=(uint8_t)halt_out;else if(i!=0&&i!=0x80){stall();return;}}reply(b,2,n);return;
 }else if(t==2&&(r==1||r==3)&&!v&&!n&&(i==0x81||i==2)){
  if(state>=1&&state<=3){fail(5);}halt(i==0x81?1:2,r==3);ack();return;
 }else if(t==0x81&&r==10&&!v&&!i&&n==1&&configured){b[0]=0;reply(b,1,n);return;}
 else if(t==1&&r==11&&!v&&!i&&!n&&configured){ack();return;}
 // START: wValue MiB, wIndex mode (0 PIO IN, 1 DMA IN, 2 PIO OUT, 3 DMA OUT).
 else if(t==0x40&&r==0xb0&&!n&&configured&&(state==0||state==4)&&!errcode&&!halt_in&&!halt_out&&stream_mode_ok(i,v,mps)){
  if(i==1||i==3){if(!dma_init()){errcode=8;state=5;stall();return;}}else{R8(VEND)=0;barrier();}
  mode=i;total=(uint32_t)v<<20;offset=pio_bytes=dma_done=dma_count=mismatches=elapsed=0;
  started=timer32();state=1;ack();return;
 }else if(t==0xc0&&r==0xb1&&!v&&!i&&configured){status_reply(n);return;}
 else if(t==0x40&&r==0xb2&&!v&&!i&&!n&&configured&&(state==0||state==4||state==5)){
  // ACK before reset; return on timer in main loop.
  state=6;started=timer32();ack();return;
 }
 stall();
}
static void poll_control(void){
 unsigned irq=R8(IRQ);if(irq)R8(IRQ)=(uint8_t)irq;
 unsigned tx=R16(TXIRQ),rx=R16(RXIRQ);
 if(tx)R16(TXIRQ)=(uint16_t)tx;if(rx)R16(RXIRQ)=(uint16_t)rx;
 if(irq&4){reset();return;}
 sel(0);unsigned csr=R16(TXCSR);
 if(csr&0x10){R16(TXCSR)=0x80;addr=256;ep0_active=0;csr=R16(TXCSR);}
 if(csr&4){R16(TXCSR)=0;ep0_active=0;csr=R16(TXCSR);}
 if((tx&1)&&addr<128&&!(csr&2)){R8(FADDR)=(uint8_t)addr;addr=256;}
 if(csr&1){
  unsigned n=R16(COUNT)&0x7f;
  ep0_active=0;
  if(n==8){uint8_t p[8];get(0,p,8);setup(p);}
  else{while(n--)(void)R8(0);stall();}
 }else if(ep0_active&&(tx&1)&&!(csr&2)){ep0_next();}
}
static void finished(void){
 if(mode==3){
  cache_rx_range(CFT_RX_BASE-CFT_GUARD,CFT_GUARD,0);
  cache_rx_range(CFT_RX_BASE+CFT_BUFFER,CFT_GUARD,0);
  const uint32_t*a=(const uint32_t*)(CFT_RX_BASE-CFT_GUARD),*b=(const uint32_t*)(CFT_RX_BASE+CFT_BUFFER);
  for(unsigned i=0;i<CFT_GUARD/4;i++)if(a[i]!=CFT_GUARD_WORD||b[i]!=CFT_GUARD_WORD)mismatches++;
 }
 elapsed=timer32()-started;state=4;
}
static void poll_stream(void){
 if(!configured||state<1||state>3)return;
 // Bound even a stalled/abandoned benchmark, service EP0 and keys throughout.
 if((uint32_t)(timer32()-started)>1440000000u){fail(1);return;}
 if(state==2||state==3){
  if((uint32_t)(timer32()-dma_at)>120000000u){fail(2);return;}
  if(mode==3){sel(2);if(R16(RXCSR)&CFT_RXCSR_ERRORS){fail(9);return;}}
  if(state==2){if(!(R16(DMA_IRQ)&DMA_CH0))return;R32(DMA_IRQ)=DMA_CH0;barrier();state=3;}
  if(mode==1){sel(1);if(R16(TXCSR)&3u)return;}
  uint32_t done=dma_bytes;if(!dma_stop()||done!=CFT_BUFFER||done>total-offset){fail(3);return;}
  if(mode==3){
   // Verify every word, with the absolute stream offset rather than a
   // repeated pattern: a stale buffer from a prior chunk cannot pass.
   cache_rx_range(CFT_RX_BASE,CFT_BUFFER,0);
   const uint32_t*w=(const uint32_t*)(uintptr_t)CFT_RX_BASE;
   for(unsigned k=0;k<CFT_WORDS;k++)if(w[k]!=stream_word(offset/4+k))mismatches++;
  }
  dma_done+=done;dma_count++;offset+=done;state=1;
 }
 if(mode==3){
  if(offset==total){finished();return;}
  if(!dma_begin((const uint8_t*)CFT_RX_BASE,CFT_BUFFER,1))fail(7);
  return;
 }
 if(mode==2){
  sel(2);if(offset==total){finished();return;}if(!(R16(RXCSR)&1))return;
  unsigned n=R16(COUNT);
  if(n!=mps||n>total-offset){fail(6);return;}
  const uint32_t*w=(const uint32_t*)(uintptr_t)(RAM_BASE+(offset&(CFT_BUFFER-1)));
  for(unsigned k=0;k<n/4;k++)if(R32(8)!=w[k])mismatches++;
  offset+=n;pio_bytes+=n;barrier();R16(RXCSR)=0;return;
 }
 sel(1);if(R16(TXCSR)&((offset==total||mode==1)?3u:1u))return;
 if(offset==total){finished();return;}
 if(mode==1){
  if(!dma_begin((const uint8_t*)RAM_BASE,CFT_BUFFER,0))fail(7);
  return;
 }
 const uint32_t*w=(const uint32_t*)(uintptr_t)(RAM_BASE+(offset&(CFT_BUFFER-1)));
 for(unsigned k=0;k<mps/4;k++)R32(4)=w[k];
 offset+=mps;pio_bytes+=mps;barrier();R16(TXCSR)=TXMODE|1;
}
void usb_main(void){
 dpb=1;
 // FEL LaunchUSBTest format reused, fixed 128 MiB mapping; separate RX buffer and guards.
 if(MMIO32(RAM_CONFIG+36)!=1||MMIO32(RAM_CONFIG+8)!=1||MMIO32(RAM_CONFIG)!=RAM_MAGIC||MMIO32(RAM_CONFIG+4)!=RAM_MIN_BLOCKS||!cache_enable(RAM_MIN_BLOCKS)){
  if(request_fel())return_fel();for(;;){}
 }
 R8(POWER)=0;barrier();
 uint32_t*w=(uint32_t*)RAM_BASE;for(unsigned i=0;i<CFT_WORDS;i++)w[i]=stream_word(i);
 uint32_t*rx=(uint32_t*)CFT_RX_BASE;for(unsigned i=0;i<CFT_WORDS;i++)rx[i]=~stream_word(i);
 uint32_t*before=(uint32_t*)(CFT_RX_BASE-CFT_GUARD),*after=(uint32_t*)(CFT_RX_BASE+CFT_BUFFER);
 for(unsigned i=0;i<CFT_GUARD/4;i++)before[i]=after[i]=CFT_GUARD_WORD;
 cache_publish_ramdisk();R8(VEND)=0;barrier();
 disconnect_delay();
 R16(TXIE)=1;R16(RXIE)=0;R8(IE)=0x27;
 R8(IRQ)=0xff;R16(TXIRQ)=0xffff;R16(RXIRQ)=0xffff;
 reset();R16(TXIE)=3;R16(RXIE)=4;
 keys_init();R8(POWER)=0x60;barrier();
 for(;;){
  poll_control();poll_stream();
  if(poll_keys()||vbus_lost()||(state==6&&(uint32_t)(timer32()-started)>=4800000u)){
   if(request_fel())return_fel();
  }
 }
}
void *memset(void*p,int v,size_t n){uint8_t*d=p;while(n--)*d++=(uint8_t)v;return p;}
void *memcpy(void*p,const void*q,size_t n){uint8_t*d=p;const uint8_t*s=q;while(n--)*d++=*s++;return p;}
