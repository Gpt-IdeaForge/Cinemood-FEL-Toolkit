/* Experimental private-test A33 USB gadget, high/full speed, PIO only.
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
#define TX_MODE 0x2000
#define CFG ((volatile const uint32_t *)0x5000u)
static disk_t disk;
static unsigned configured,epoch,need_reset,halt_in,halt_out,pending_addr=256;
static unsigned command_epoch,packet=64,ever_configured,exit_pending,suspended,suspend_polls;
static uint32_t flags,sd_irq,sd_r1;
static unsigned bot_seen;
#define FLAG_HS 1u
#define FLAG_MULTI 2u
#define FLAG_TEST 4u
static unsigned high_speed(void){return (flags&FLAG_HS)&&(U8(POWER)&0x10);}
static io_t io;
static const uint8_t dev_desc[]={18,1,0x00,0x02,0,0,0,64,0x09,0x12,0x01,0x00,0x01,0x00,1,2,3,1};
static const uint8_t qualifier[]={10,6,0,2,0,0,0,64,1,0};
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
/* Restore the known working byte-wide USB FIFO accesses in every profile.
 * The word-wide PIO optimization is deliberately isolated from this test. */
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
 packet=high_speed()?512u:64u;io.packet=packet;
 unsigned fifo_size=packet==512?6:3;
 sel(EP_IN);U16(TXMAXP)=packet;U8(TXFIFOSZ)=(uint8_t)fifo_size;U16(TXFIFOADD)=8;
 U16(TXCSR)=TX_MODE|0x48;U16(TXCSR)=TX_MODE|0x48;U16(TXCSR)=TX_MODE;
 sel(EP_OUT);U16(RXMAXP)=packet;U8(RXFIFOSZ)=(uint8_t)fifo_size;U16(RXFIFOADD)=(uint16_t)(8+packet/8);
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
 configured=0;pending_addr=256;++epoch;suspended=0;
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
  case 2:case 7:if((v&255)==0){
   if(!(flags&FLAG_HS)){
    if((v>>8)==2){ep0_reply(cfg_desc,sizeof(cfg_desc),n);return;}
    break;
   }
   unsigned m=high_speed()?512u:64u;
   if((v>>8)==7)m=m==512u?64u:512u;
   for(unsigned i=0;i<sizeof(cfg_desc);i++)tmp[i]=cfg_desc[i];
   tmp[1]=(uint8_t)(v>>8);tmp[22]=tmp[29]=(uint8_t)m;tmp[23]=tmp[30]=(uint8_t)(m>>8);
   ep0_reply(tmp,sizeof(cfg_desc),n);return;
  }break;
  case 6:if((flags&FLAG_HS)&&(v&255)==0){ep0_reply(qualifier,sizeof(qualifier),n);return;}break;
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
  default:break;
  }
 }else if(t==0&&req==5&&v<128&&idx==0&&n==0){pending_addr=v;ep0_ack();return;}
 else if(t==0&&req==9&&v<=1&&idx==0&&n==0){
  if(!v&&configured)exit_pending=1;
  ++epoch;configured=v;if(v)ever_configured=1;endpoint_init();ep0_ack();return;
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
 if(ever_configured&&(irq&0x20))exit_pending=1; /* physical USB disconnect */
 if(irq&2){suspended=0;suspend_polls=0;}
 if(bot_seen&&(irq&1)){suspended=1;suspend_polls=0;}
 /* Windows can remove the USB device by suspending/disabling the port
  * without sending a SCSI eject. A long idle suspend is also an exit.
  * Resume/reset cancels it. Never exit in the middle of an SD transfer. */
 if(suspended&&++suspend_polls==60000000u)exit_pending=1;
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
static int alive(void){usb_poll();return configured&&epoch==command_epoch&&!need_reset&&!exit_pending;}
static int bulk_in(const uint8_t *p,uint32_t n){
 /* A zero-length packet is intentional for short BOT transfers. */
 do{
  unsigned k=min(n,packet);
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
  if(k==0||k>packet||k>n){need_reset=1;return -1;}
  get_bytes(EP_OUT,p,k);U16(RXCSR)=0;
  p+=k;n-=k;
 }
 return 0;
}
static unsigned sd_failed;
static int sd_read(uint32_t lba,uint32_t count,uint8_t *b){
 if(sd_failed||!count||count>CFT_BATCH||lba>=disk.blocks||count>disk.blocks-lba)return -1;
 sd_irq=sd_r1=0;
 /* Fixed CMD17/CMD18, hardware auto-CMD12 for multi-block reads.
  * No command number or write direction is accepted from the host. */
 S(0)=0x80000000u;S(0x10)=512;S(0x14)=512u*count;S(0x38)=0xffffffffu;
 S(0x1c)=lba;S(0x18)=count==1?0x80002351u:0x80003352u;barrier();
 uint32_t irq=0,limit=0xffffu;
 do{irq=S(0x38);if(irq&0xbfc2u)goto fail;if(!limit--)goto fail;}while(!(irq&4));
 sd_r1=S(0x20);if(sd_r1&0xfdffe008u)goto fail;
 limit=0x1fffffu;
 for(unsigned i=0;i<128u*count;){
  irq=S(0x38);if(irq&0xbfc2u)goto fail;if(!limit--)goto fail;
  if(S(0x3c)&4)continue;
  uint32_t v=S(0x200);
  ((uint32_t *)b)[i++]=v;
 }
 limit=0x1fffffu;
 do{irq=S(0x38);if(irq&0xbfc2u)goto fail;if(!limit--)goto fail;}while(!(irq&(count==1?8u:0x4000u)));
 sd_irq=irq;S(0x38)=irq;return 0;
 fail:
 sd_irq=irq;
 /* Do not keep reading after an uncertain command. Stop a possibly active
  * multi-block transfer with the fixed abort command; require fresh FEL. */
 sd_failed=1;
 if(count>1){
  S(0x38)=0xffffffffu;S(0x1c)=0;S(0x18)=0x8000414cu;barrier();
  for(limit=0x1fffffu;limit&&!(S(0x38)&4);--limit){}
 }
 return -1;
}
static io_t io={bulk_in,bulk_out,sd_read,64,1};
static uint32_t crc32_update(uint32_t crc,const uint8_t *p,unsigned n){
 while(n--){crc^=*p++;for(unsigned i=0;i<8;i++)crc=(crc>>1)^((0u-(crc&1u))&0xedb88320u);}
 return crc;
}
/* Execute the exact MSC SD reader in FEL before USB takeover. Check both
 * single-sector and multi-block contents against each other, not just status. */
static void self_test(void){
 volatile uint32_t *r=(volatile uint32_t *)0x5040u;
 unsigned count=(flags&FLAG_MULTI)?CFT_BATCH:1;
 uint32_t crc=0xffffffffu;
 r[1]=0;r[2]=0;r[3]=0;r[4]=0;r[5]=0;r[6]=0;r[7]=count;
 for(unsigned i=0;i<count;i++){
  if(sd_read(i,1,cft_batch)){r[1]=1;goto done;}
  crc=crc32_update(crc,cft_batch,512);
  if(!i)r[2]=~crc;
 }
 r[3]=~crc;
 if(count>1){
  if(sd_read(0,count,cft_batch)){r[1]=2;goto done;}
  r[4]=~crc32_update(0xffffffffu,cft_batch,count*512u);
  if(r[3]!=r[4])r[1]=3;
 }
 done:r[5]=sd_irq;r[6]=sd_r1;barrier();r[0]=0x4d535450u;barrier();
}
static void restore_sd(void){
 static const uint32_t addrs[]={0x01c20848u,0x01c2084cu,0x01c2085cu,0x01c20864u,0x01c20060u,0x01c202c0u,0x01c20090u};
 static const uint8_t order[]={5,6,4,0,1,2,3};
 /* The host checked the original reset state before taking ownership. */
 for(unsigned i=0;i<7;i++){unsigned k=order[i];*(volatile uint32_t *)(uintptr_t)addrs[k]=CFG[8+k];barrier();}
}
int mass_main(void){
 if(CFG[0]!=0x4d534333u||CFG[1]==0||CFG[15]>7){return 0;}
 flags=CFG[15];
 disk.blocks=CFG[1];io.batch=(flags&FLAG_MULTI)?CFT_BATCH:1;
 if(flags&FLAG_TEST){self_test();return 0;}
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
 U8(POWER)=(flags&FLAG_HS)?0x60:0x40;barrier(); /* negotiated USB speed */
 for(;;){
  usb_poll();
  if(exit_pending||disk.eject)break;
  if(!configured||need_reset||halt_out||halt_in)continue;
  sel(EP_OUT);
  if(!(U16(RXCSR)&1))continue;
  unsigned n=U16(RXCOUNT);uint8_t cbw[31];
  if(n!=31){for(unsigned i=0;i<min(n,packet);i++)fifo_get(EP_OUT);U16(RXCSR)=0;need_reset=1;ep_halt(EP_IN,1);ep_halt(EP_OUT,1);continue;}
  get_bytes(EP_OUT,cbw,31);U16(RXCSR)=0;command_epoch=epoch;
  int r=bot_command(&disk,&io,cbw,31);
  if(r==0)bot_seen=1;
  if(disk.eject||exit_pending)break;
  if(r==-2||(r==-1&&epoch==command_epoch&&configured)){
   need_reset=1;ep_halt(EP_IN,1);ep_halt(EP_OUT,1);
  }
 }
 /* CSW has left the FIFO. Allow status stage to complete on unconfigure,
  * disconnect, then hand the CPU to the normal A33 FEL BootROM entry.
  * There are no pending writes, and no card/RTC/PMIC state is modified. */
 for(volatile unsigned i=0;i<100000u;i++)__asm__ volatile("nop");
 U8(POWER)=0;barrier();delay_disconnect();
 U16(INTRTXE)=0;U16(INTRRXE)=0;U8(INTRUSBE)=0;
 reset_bus();U8(INTRUSB)=0xff;U16(INTRTX)=0xffff;U16(INTRRX)=0xffff;
 restore_sd();
 /* Reset only USB0 controller, keeping the PHY and rails untouched. BROM
  * performs a new USB enumeration instead of finishing the old EXECUTE. */
 volatile uint32_t *rst=(volatile uint32_t *)0x01c202c0u;
 uint32_t old=*rst;*rst=old&~(1u<<24);barrier();
 for(volatile unsigned i=0;i<1000u;i++)__asm__ volatile("nop");
 *rst=old;barrier();return 1;
}
/* Freestanding compiler support: no libc, no allocation. */
void *memset(void *p,int v,size_t n){uint8_t *q=p;while(n--)*q++=(uint8_t)v;return p;}
void *memcpy(void *p,const void *q,size_t n){uint8_t *d=p;const uint8_t *s=q;while(n--)*d++=*s++;return p;}
