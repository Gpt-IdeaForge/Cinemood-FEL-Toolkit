/* 0.5.1: volatile read-only RAM disk, USB 2.0 HS/FS. No SD access. */
#include "bot.h"
#include "keyhold.h"
#include "ramdisk.h"
#include "cache.h"
#include <stddef.h>
#define BASE 0x01c19000u
#define R8(o) (*(volatile uint8_t *)(uintptr_t)(BASE+(o)))
#define R16(o) (*(volatile uint16_t *)(uintptr_t)(BASE+(o)))
enum {POWER=0x40,INDEX=0x42,VEND=0x43,TXIRQ=0x44,RXIRQ=0x46,TXIE=0x48,RXIE=0x4a,IRQ=0x4c,IE=0x50,TXMAX=0x80,TXCSR=0x82,RXMAX=0x84,RXCSR=0x86,COUNT=0x88,TXSIZE=0x90,TXADDR=0x92,RXSIZE=0x94,RXADDR=0x96,FADDR=0x98};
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
static unsigned configured,addr,halt_in,halt_out,need_reset;
static unsigned state,offset,mps=64,ejected;
static uint32_t disk_blocks,detach_at,stop_at;
static unsigned detach_pending,deconfig_pending,had_config,stop_pending;
static keyhold_t keyhold;
static uint32_t old_key_ctrl,old_key_intc;
static unsigned keys_enabled;
enum {WAIT_CBW,DATA_IN,WAIT_CLEAR,CSW,CSW_SENT,RESET_REQUIRED};
static const uint8_t dev[]={18,1,0,2,0,0,0,64,9,0x12,1,0,1,5,1,2,3,1};
static const uint8_t qualifier[]={10,6,0,2,0,0,0,64,1,0};
static const uint8_t cfg[]={9,2,32,0,1,1,0,0x80,250,9,4,0,0,2,8,6,0x50,0,7,5,0x81,2,64,0,0,7,5,0x02,2,64,0,0};
static void barrier(void){__asm__ volatile("dsb sy":::"memory");}
static void sel(unsigned ep){R8(INDEX)=(uint8_t)ep;}
static unsigned min(unsigned a,unsigned b){return a<b?a:b;}
static unsigned val(const volatile uint8_t*p){return p[0]|((unsigned)p[1]<<8);}
static void get(unsigned ep,uint8_t*p,unsigned n){while(n--)*p++=R8(ep*4);}
static void put(unsigned ep,const uint8_t*p,unsigned n){while(n--)R8(ep*4)=*p++;}
static void reset_bot(void){bot_init(&bot);bot_medium(&bot,(const uint8_t*)RAM_BASE,disk_blocks);}
static void endpoints(void){
 mps=(R8(POWER)&0x10)?512:64;
 sel(1);R16(TXMAX)=(uint16_t)mps;R8(TXSIZE)=mps==512?6:3;R16(TXADDR)=64;
 R16(TXCSR)=TXMODE|0x48;R16(TXCSR)=TXMODE|0x48;R16(TXCSR)=TXMODE;
 sel(2);R16(RXMAX)=(uint16_t)mps;R8(RXSIZE)=mps==512?6:3;R16(RXADDR)=128;
 R16(RXCSR)=0x90;R16(RXCSR)=0x90;R16(RXCSR)=0;
 halt_in=halt_out=need_reset=0;state=WAIT_CBW;offset=0;stop_pending=0;reset_bot();sel(0);
}
static void halt(unsigned ep,unsigned on){
 sel(ep);
 if(ep==1){halt_in=on;R16(TXCSR)=TXMODE|(on?0x10:0x48);}
 else {halt_out=on;R16(RXCSR)=on?0x20:0x90;}
 sel(0);
}
static void bad(void){need_reset=1;state=RESET_REQUIRED;halt(1,1);halt(2,1);}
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
  unsigned previous=configured;
  configured=v;endpoints();ack();
  if(v){had_config=1;detach_pending=deconfig_pending=stop_pending=0;}
  else if(previous){deconfig_pending=1;detach_at=timer32();}
  return;
 }
 else if(t==0x80&&r==8&&!v&&!i&&n==1){b[0]=(uint8_t)configured;reply(b,1,n);return;}
 else if((t==0x80||t==0x81||t==0x82)&&r==0&&!v&&n==2){
  b[0]=b[1]=0;
  if(t==0x82){if(i==0x81)b[0]=(uint8_t)halt_in;else if(i==2)b[0]=(uint8_t)halt_out;else if(i!=0&&i!=0x80){stall();return;}}
  reply(b,2,n);return;
 }else if(t==2&&(r==1||r==3)&&!v&&!n&&(i==0x81||i==2)){halt(i==0x81?1:2,r==3);ack();return;}
 else if(t==0x81&&r==10&&!v&&!i&&n==1&&configured){b[0]=0;reply(b,1,n);return;}
 else if(t==1&&r==11&&!v&&!i&&!n&&configured){ack();return;}
 else if(t==0xa1&&r==0xfe&&!v&&!i&&n==1&&configured){b[0]=0;reply(b,1,n);return;}
 else if(t==0x21&&r==0xff&&!v&&!i&&!n&&configured){
  /* BOT reset preserves halt and data toggles; CLEAR_FEATURE clears toggle. */
  need_reset=0;state=WAIT_CBW;offset=0;stop_pending=0;reset_bot();
  sel(1);R16(TXCSR)=TXMODE|8|(halt_in?0x10:0);
  sel(2);R16(RXCSR)=0x10|(halt_out?0x20:0);
  ack();return;
 }
 stall(); // Unsupported requests
}
static void poll_control(void){
 unsigned irq=R8(IRQ);if(irq)R8(IRQ)=(uint8_t)irq;
 unsigned tx=R16(TXIRQ),rx=R16(RXIRQ);
 if(tx)R16(TXIRQ)=(uint16_t)tx;if(rx)R16(RXIRQ)=(uint16_t)rx;
 if(irq&4){detach_pending=deconfig_pending=stop_pending=0;reset();return;}
 if(irq&2){detach_pending=0;} // resume is not eject
 if((irq&0x20)&&had_config){detach_pending=1;detach_at=timer32();}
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
static void poll_bot(void){
 if(!configured||need_reset)return;
 if(state==WAIT_CBW){
  if(halt_out||halt_in)return;
  sel(2);if(!(R16(RXCSR)&1))return;
  unsigned n=R16(COUNT);uint8_t c[31];
  if(n!=31){for(unsigned k=0;k<min(n,mps);k++)(void)R8(8);R16(RXCSR)=0;bad();return;}
  get(2,c,31);R16(RXCSR)=0;detach_pending=stop_pending=0;
  if(bot_plan(&bot,c,31)){bad();return;}
  offset=0;if(bot.stall_out)halt(2,1);
  state=bot.wire?DATA_IN:bot.stall_in?WAIT_CLEAR:CSW;
  if(state==WAIT_CLEAR)halt(1,1);
 }
 if(state==WAIT_CLEAR){if(halt_in)return;state=CSW;}
 if(halt_in)return;
 sel(1);if(R16(TXCSR)&1)return; // NAK/pending, keep serving endpoint zero
 if(state==DATA_IN){
  if(offset<bot.wire){
   unsigned n=min(mps,bot.wire-offset);
   const uint8_t*p=bot_payload(&bot,offset,n);
   if(p&&!(n&3)&&!((uintptr_t)p&3)){
    const uint32_t*w=(const uint32_t*)p;
    for(unsigned k=0;k<n/4;k++)R32(4)=w[k];
   }else for(unsigned k=0;k<n;k++)R8(4)=bot_byte(&bot,offset+k);
   offset+=n;barrier();R16(TXCSR)=TXMODE|1;return;
  }
  if(bot.stall_in){state=WAIT_CLEAR;halt(1,1);return;}
  state=CSW;
 }
 if(state==CSW){put(1,bot.csw,13);barrier();R16(TXCSR)=TXMODE|1;state=CSW_SENT;if(bot.eject&&bot.status==0){stop_pending=1;stop_at=timer32();}return;}
 if(state==CSW_SENT){if(bot.eject&&bot.status==0)ejected=1;if(bot.reset_after){need_reset=1;state=RESET_REQUIRED;}else state=WAIT_CBW;}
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
/* Immutable RAM disk, hence no writes to finish. Only after a physical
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
static unsigned host_detached(void){
 // A previously accepted explicit STOP can remain queued if the host
 // removes the interface before taking the CSW. Only the read-only disk
 // permits this bounded escape; ordinary idle/suspend is never enough.
 if(stop_pending&&(uint32_t)(timer32()-stop_at)>=12000000u)return 1;
 if(deconfig_pending){
  sel(0);
  if((uint32_t)(timer32()-detach_at)>=6000000u)return 1;
 }
 return detach_pending&&(uint32_t)(timer32()-detach_at)>=12000000u;
}
void usb_main(void){
 disk_blocks=MMIO32(RAM_CONFIG+4);
 if(MMIO32(RAM_CONFIG)!=RAM_MAGIC||!ramdisk_size_ok(disk_blocks)||MMIO32(RAM_CONFIG+8)>1||!MMIO32(RAM_CONFIG+32)||!cache_enable(disk_blocks)){
  if(request_fel())return_fel();for(;;){}
 }
 // Re-use the verified, powered BootROM PHY. No shared register writes.
 R8(POWER)=0;barrier();
 if(!ramdisk_init((uint8_t*)RAM_BASE,disk_blocks,MMIO32(RAM_CONFIG+8),MMIO32(RAM_CONFIG+32))){if(request_fel())return_fel();for(;;){}}
 disconnect_delay();
 R8(VEND)=0;
 R16(TXIE)=1;R16(RXIE)=0;R8(IE)=0x27;
 R8(IRQ)=0xff;R16(TXIRQ)=0xffff;R16(RXIRQ)=0xffff;
 reset();R16(TXIE)=3;R16(RXIE)=4;
 keys_init();
 R8(POWER)=0x60;barrier(); // HS-capable, soft-connect; FS fallback at reset
 unsigned exit_pending=0;uint32_t exit_start=0;
 for(;;){
  poll_control();
  if(!exit_pending||state!=WAIT_CBW)poll_bot();
  if(!exit_pending&&(ejected||host_detached()||poll_keys()||vbus_lost())){exit_pending=1;exit_start=timer32();}
  // Let an outstanding BOT response finish, do not accept a new CBW.
  // Bounded escape for a stalled host is safe ONLY with this immutable synthetic test medium.
  if(exit_pending&&(!configured||state==WAIT_CBW||state==RESET_REQUIRED||(uint32_t)(timer32()-exit_start)>=12000000u)){
   if(request_fel())return_fel();
   exit_pending=0;ejected=0;detach_pending=deconfig_pending=stop_pending=0; // flag unavailable; leave USB active, require another press
  }
 }
}
void *memset(void*p,int v,size_t n){uint8_t*d=p;while(n--)*d++=(uint8_t)v;return p;}
void *memcpy(void*p,const void*q,size_t n){uint8_t*d=p;const uint8_t*s=q;while(n--)*d++=*s++;return p;}
