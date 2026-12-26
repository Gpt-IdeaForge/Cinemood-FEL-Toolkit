/* Experimental private-test A33 USB gadget, full speed, PIO only.
 * USB 1209:0001 is pid.codes' non-unique private testing PID. Not for
 * production or distribution of devices. CFT + random serial identifies
 * the particular session. No SD write commands or write path exist here.
 *
 * The FEL host has already initialized MMC2, selected a SDHC/SDXC card,
 * checked 3 sectors, and set a conservative clock. USB PHY is already
 * powered and in peripheral mode by the Allwinner BootROM.
 */
#include "scsi.h"
#define USB 0x01c19000u
#define SD  0x01c11000u
#define U8(o) (*(volatile uint8_t *)(uintptr_t)(USB+(o)))
#define U16(o) (*(volatile uint16_t *)(uintptr_t)(USB+(o)))
#define S(o) (*(volatile uint32_t *)(uintptr_t)(SD+(o)))
#define POWER 0x40
#define DEVCTL 0x41
#define INDEX 0x42
#define VEND 0x43
#define INTRTX 0x44
#define INTRRX 0x46
#define INTRTXE 0x48
#define INTRRXE 0x4a
#define INTRUSB 0x4c
#define INTRUSBE 0x50
#define TXMAXP 0x80
#define TXCSR 0x82
#define RXMAXP 0x84
#define RXCSR 0x86
#define RXCOUNT 0x88
#define TXFIFOSZ 0x90
#define TXFIFOADD 0x92
#define RXFIFOSZ 0x94
#define RXFIFOADD 0x96
#define FADDR 0x98
#define EP_IN 1
#define EP_OUT 2
#define PACKET 64
#define TX_MODE 0x2000
#define CFG ((volatile const uint32_t *)0x5000u)
static disk_t disk;
static unsigned configured,epoch,need_reset,halt_in,halt_out,pending_addr=256;
static unsigned command_epoch;
static const uint8_t dev_desc[]={18,1,0x00,0x02,0,0,0,64,0x09,0x12,0x01,0x00,0x01,0x00,1,2,3,1};
static const uint8_t cfg_desc[]={
 9,2,32,0,1,1,0,0x80,250,
 9,4,0,0,2,8,6,0x50,0,
 7,5,0x81,2,64,0,0,
 7,5,0x02,2,64,0,0
};
static void barrier(void){__asm__ volatile("dsb sy" ::: "memory");}
static void sel(unsigned ep){U8(INDEX)=(uint8_t)ep;}
static uint8_t fifo_get(unsigned ep){return U8(ep*4);}
static void fifo_put(unsigned ep,uint8_t v){U8(ep*4)=v;}
static void get_bytes(unsigned ep,uint8_t *p,unsigned n){while(n--)*p++=fifo_get(ep);}
static void put_bytes(unsigned ep,const uint8_t *p,unsigned n){while(n--)fifo_put(ep,*p++);}
static unsigned slen(const char *p){unsigned n=0;while(p[n])n++;return n;}
static unsigned min(unsigned a,unsigned b){return a<b?a:b;}
static uint32_t le16(const uint8_t *p){return (uint32_t)p[0]+((uint32_t)p[1]<<8);}
static void delay_disconnect(void){
 /* Busy delay: intentionally much longer than USB disconnect detection.
  * No writes to CCU/PHY/PMIC/timers. */
 for(volatile unsigned i=0;i<20000000u;i++)__asm__ volatile("nop");
}
static void endpoint_init(void){
 sel(EP_IN);U16(TXMAXP)=PACKET;U8(TXFIFOSZ)=3;U16(TXFIFOADD)=8;
 U16(TXCSR)=TX_MODE|0x48;U16(TXCSR)=TX_MODE|0x48;U16(TXCSR)=TX_MODE;
 sel(EP_OUT);U16(RXMAXP)=PACKET;U8(RXFIFOSZ)=3;U16(RXFIFOADD)=16;
 U16(RXCSR)=0x90;U16(RXCSR)=0x90;U16(RXCSR)=0;
 halt_in=halt_out=0;need_reset=0;barrier();sel(0);
}
static void ep_halt(unsigned ep,unsigned halt){
 sel(ep);
 if(ep==EP_IN){halt_in=halt;U16(TXCSR)=TX_MODE|(halt?0x10:0x48);}
 else {halt_out=halt;U16(RXCSR)=halt?0x20:0x90;}
 sel(0);
}
static void reset_bus(void){
 configured=0;pending_addr=256;++epoch;
 sel(0);U8(FADDR)=0;U16(TXCSR)=0;
 endpoint_init();
}
static void ep0_stall(void){sel(0);U16(TXCSR)=0x60;}
static void ep0_ack(void){sel(0);U16(TXCSR)=0x48;}
static void ep0_reply(const uint8_t *p,unsigned n,unsigned want){
 sel(0);n=min(n,want);U16(TXCSR)=0x40;
 put_bytes(0,p,n);barrier();U16(TXCSR)=0x0a;
}
static void handle_setup(const uint8_t *p){
 unsigned t=p[0],req=p[1],v=le16(p+2),idx=le16(p+4),n=le16(p+6);
 uint8_t tmp[64];
 if(t==0x80&&req==6){ /* descriptors, all <= EP0 max packet */
  switch(v>>8){
  case 1:if((v&255)==0){ep0_reply(dev_desc,sizeof(dev_desc),n);return;}break;
  case 2:if((v&255)==0){ep0_reply(cfg_desc,sizeof(cfg_desc),n);return;}break;
  case 3:{
   unsigned k=v&255,len=0;const char *str=0;
   if(k==0){tmp[0]=4;tmp[1]=3;tmp[2]=9;tmp[3]=4;ep0_reply(tmp,4,n);return;}
   if(k==1)str="IdeaForge";
   if(k==2)str="Cinemood SD (Read Only)";
   if(k==3){str=disk.serial;len=19;}
   if(str){if(!len)len=slen(str);if(len<=31){tmp[0]=(uint8_t)(2+2*len);tmp[1]=3;
    for(unsigned i=0;i<len;i++){tmp[2+2*i]=(uint8_t)str[i];tmp[3+2*i]=0;}
    ep0_reply(tmp,tmp[0],n);return;}}
   break;
  }
  default:break; /* no high-speed qualifier in full-speed-only preview */
  }
 }else if(t==0&&req==5&&v<128&&idx==0&&n==0){pending_addr=v;ep0_ack();return;}
 else if(t==0&&req==9&&v<=1&&idx==0&&n==0){
  ++epoch;configured=v;endpoint_init();ep0_ack();return;
 }else if(t==0x80&&req==8&&v==0&&idx==0&&n==1){tmp[0]=(uint8_t)configured;ep0_reply(tmp,1,n);return;}
 else if((t==0x80||t==0x81||t==0x82)&&req==0&&v==0&&n==2){
  tmp[0]=0;tmp[1]=0;
  if(t==0x82){if(idx==0x81)tmp[0]=(uint8_t)halt_in;else if(idx==2)tmp[0]=(uint8_t)halt_out;else if(idx!=0&&idx!=0x80){ep0_stall();return;}}
  ep0_reply(tmp,2,n);return;
 }else if(t==0x02&&(req==1||req==3)&&v==0&&n==0&&(idx==0x81||idx==2)){
  ep_halt(idx==0x81?EP_IN:EP_OUT,req==3);ep0_ack();return;
 }else if(t==0x81&&req==10&&idx==0&&v==0&&n==1&&configured){tmp[0]=0;ep0_reply(tmp,1,n);return;}
 else if(t==0x01&&req==11&&idx==0&&v==0&&n==0&&configured){ep0_ack();return;}
 else if(t==0xa1&&req==0xfe&&v==0&&idx==0&&n==1&&configured){tmp[0]=0;ep0_reply(tmp,1,n);return;}
 else if(t==0x21&&req==0xff&&v==0&&idx==0&&n==0&&configured){
  /* BOT reset invalidates any in-flight read or discarded host OUT data. */
  ++epoch;endpoint_init();ep0_ack();return;
 }
 ep0_stall();
}
static void usb_poll(void){
 uint8_t irq=U8(INTRUSB);if(irq)U8(INTRUSB)=irq;
 uint16_t tx=U16(INTRTX),rx=U16(INTRRX);
 if(tx)U16(INTRTX)=tx;if(rx)U16(INTRRX)=rx;
 if(irq&4){reset_bus();return;} /* USB reset */
 sel(0);
 uint16_t csr=U16(TXCSR);
 if(csr&0x10){U16(TXCSR)=0x80;pending_addr=256;csr=U16(TXCSR);}
 if(csr&4){U16(TXCSR)=0;csr=U16(TXCSR);}
 if((tx&1)&&pending_addr<128&&!(csr&2)){
  U8(FADDR)=(uint8_t)pending_addr;pending_addr=256;
 }
 if(csr&1){
  unsigned n=U16(RXCOUNT)&0x7f;
  if(n==8){uint8_t p[8];get_bytes(0,p,8);handle_setup(p);}
  else {while(n--)fifo_get(0);ep0_stall();}
 }
}
static int alive(void){usb_poll();return configured&&epoch==command_epoch&&!need_reset;}
static int bulk_in(const uint8_t *p,uint32_t n){
 /* A zero-length packet is intentional for short BOT transfers. */
 do{
  unsigned k=min(n,PACKET);
  for(;;){
   if(!alive())return -1;
   sel(EP_IN);
   if(halt_in)return -1;
   if(!(U16(TXCSR)&1))break;
  }
  put_bytes(EP_IN,p,k);barrier();U16(TXCSR)=TX_MODE|1;
  p+=k;n-=k;
 }while(n);
 /* USB reset or class reset aborts; don't send CSW before data has left. */
 for(;;){if(!alive())return -1;sel(EP_IN);if(halt_in)return -1;if(!(U16(TXCSR)&1))return 0;}
}
static int bulk_out(uint8_t *p,uint32_t n){
 while(n){
  for(;;){if(!alive())return -1;sel(EP_OUT);if(halt_out)return -1;if(U16(RXCSR)&1)break;}
  unsigned k=U16(RXCOUNT);
  if(k==0||k>PACKET||k>n){need_reset=1;return -1;}
  get_bytes(EP_OUT,p,k);U16(RXCSR)=0;
  p+=k;n-=k;
 }
 return 0;
}
static int sd_read(uint32_t lba,uint8_t *b){
 if(lba>=disk.blocks)return -1;
 /* Fixed CMD17 only: no caller-controlled command number, data direction,
  * or SD write/erase operations. Match the verified A33 SD probe. */
 S(0)=0x80000000u;S(0x10)=512;S(0x14)=512;S(0x38)=0xffffffffu;
 S(0x1c)=lba;S(0x18)=0x80002351u;barrier();
 uint32_t irq,limit=0xffffu;
 do{irq=S(0x38);if(irq&0xbfc2u)return -1;if(!limit--)return -1;}while(!(irq&4));
 if(S(0x20)&0xfdffe008u)return -1;
 limit=0x1fffffu;
 for(unsigned i=0;i<128;){
  irq=S(0x38);if(irq&0xbfc2u)return -1;if(!limit--)return -1;
  if(S(0x3c)&4)continue;
  uint32_t v=S(0x200);
  b[4*i]=(uint8_t)v;b[4*i+1]=(uint8_t)(v>>8);b[4*i+2]=(uint8_t)(v>>16);b[4*i+3]=(uint8_t)(v>>24);++i;
 }
 limit=0x1fffffu;
 do{irq=S(0x38);if(irq&0xbfc2u)return -1;if(!limit--)return -1;}while(!(irq&8));
 S(0x38)=irq;return 0;
}
static const io_t io={bulk_in,bulk_out,sd_read};
void mass_main(void){
 if(CFG[0]!=0x4d534331u||CFG[1]==0){return;}
 disk.blocks=CFG[1];
 volatile const char *serial=(volatile const char *)(0x5000u+8);
 for(unsigned i=0;i<19;i++)disk.serial[i]=serial[i];
 /* Reuse the BootROM peripheral PHY, release USB pull-up and re-enumerate.
  * Do not change any shared clocks, PHY tuning, regulator or SD power. */
 U8(POWER)=0;barrier();delay_disconnect();
 U8(VEND)=0;
 U16(INTRTXE)=1;U16(INTRRXE)=0;U8(INTRUSBE)=0xff;
 U8(INTRUSB)=0xff;U16(INTRTX)=0xffff;U16(INTRRX)=0xffff;
 reset_bus();
 U16(INTRTXE)=(1u<<EP_IN)|1;U16(INTRRXE)=1u<<EP_OUT;
 U8(POWER)=0x40;barrier(); /* soft-connect, high-speed negotiation disabled */
 for(;;){
  usb_poll();
  if(!configured||need_reset||halt_out||halt_in)continue;
  sel(EP_OUT);
  if(!(U16(RXCSR)&1))continue;
  unsigned n=U16(RXCOUNT);uint8_t cbw[31];
  if(n!=31){for(unsigned i=0;i<min(n,PACKET);i++)fifo_get(EP_OUT);U16(RXCSR)=0;need_reset=1;ep_halt(EP_IN,1);ep_halt(EP_OUT,1);continue;}
  get_bytes(EP_OUT,cbw,31);U16(RXCSR)=0;command_epoch=epoch;
  int r=bot_command(&disk,&io,cbw,31);
  if(r==-2||(r==-1&&epoch==command_epoch&&configured)){
   need_reset=1;ep_halt(EP_IN,1);ep_halt(EP_OUT,1);
  }
 }
}
/* Freestanding compiler support: no libc, no allocation. */
void *memset(void *p,int v,size_t n){uint8_t *q=p;while(n--)*q++=(uint8_t)v;return p;}
void *memcpy(void *p,const void *q,size_t n){uint8_t *d=p;const uint8_t *s=q;while(n--)*d++=*s++;return p;}
