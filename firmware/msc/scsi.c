#include "scsi.h"

static uint32_t le32(const uint8_t *p){return (uint32_t)p[0]|((uint32_t)p[1]<<8)|((uint32_t)p[2]<<16)|((uint32_t)p[3]<<24);}
static uint32_t be16(const uint8_t *p){return ((uint32_t)p[0]<<8)|p[1];}
static uint32_t be32(const uint8_t *p){return ((uint32_t)p[0]<<24)|((uint32_t)p[1]<<16)|((uint32_t)p[2]<<8)|p[3];}
static void putle(uint8_t *p,uint32_t v){for(int i=0;i<4;i++){p[i]=(uint8_t)v;v>>=8;}}
static void putbe(uint8_t *p,uint32_t v){for(int i=3;i>=0;i--){p[i]=(uint8_t)v;v>>=8;}}
static unsigned min(unsigned a,unsigned b){return a<b?a:b;}
static void copy(uint8_t *p,const void *q,unsigned n){const uint8_t *s=q;while(n--)*p++=*s++;}
static void zero(uint8_t *p,unsigned n){while(n--)*p++=0;}
static void sense(disk_t *d,uint8_t k,uint8_t a){d->sense=k;d->asc=a;d->ascq=0;}
static unsigned cdb_size(uint8_t op){
 switch(op>>5){case 0:return 6;case 1:case 2:return 10;case 4:return 16;case 5:return 12;default:return 1;}
}
static int write_like(uint8_t op){
 switch(op){
 case 0x04:case 0x0a:case 0x15:case 0x2a:case 0x2e:case 0x3b:case 0x41:case 0x42:
 case 0x48:case 0x55:case 0x5f:case 0x89:case 0x8a:case 0x8e:case 0x93:case 0xaa:case 0xae:
  return 1;
 default:return 0;}
}
uint8_t cft_batch[CFT_BATCH*512u] __attribute__((aligned(4)));
int bot_command(disk_t *d,const io_t *io,const uint8_t *cbw,unsigned cbw_len){
 if(cbw_len!=31||le32(cbw)!=0x43425355||cbw[12]&0x7f||cbw[13]!=0||
    cbw[14]<1||cbw[14]>16||le32(cbw+8)>CFT_MAX_TRANSFER)return -2;
 uint32_t host=le32(cbw+8),sent=0,wire=0,consumed=0;
 uint8_t in=cbw[12]&0x80,status=0;
 const uint8_t *c=cbw+15;
 uint8_t op=c[0],buf[512],csw[13];
 uint32_t n=0,lba=0,count=0,alloc=0;
 int readcmd=0,eject=0;
 zero(buf,sizeof(buf));
 if(cbw[14]<cdb_size(op)){status=1;sense(d,5,0x24);}
 else if(write_like(op)){status=1;sense(d,7,0x27);}
 else switch(op){
 case 0x1b: /* START STOP UNIT: eject only after successful CSW */
  if(!host&&(c[4]&0xf3)==2)eject=1;
  break;
 case 0x00: /* TEST UNIT READY */
 case 0x1e: /* PREVENT/ALLOW */
 case 0x35: /* SYNCHRONIZE CACHE: nothing is dirty */
 case 0x91:
  break;
 case 0x03: /* REQUEST SENSE */
  buf[0]=0x70;buf[2]=d->sense;buf[7]=10;buf[12]=d->asc;buf[13]=d->ascq;
  n=min(18,c[4]);sense(d,0,0);break;
 case 0x12: /* INQUIRY, removable direct-access */
  if(c[1]&1){
   if(c[2]==0){buf[1]=0;buf[3]=3;buf[4]=0;buf[5]=0x80;buf[6]=0x83;n=7;}
   else if(c[2]==0x80){buf[1]=0x80;buf[3]=19;copy(buf+4,d->serial,19);n=23;}
   else if(c[2]==0x83){ /* ASCII T10 vendor ID, logical unit association */
    buf[1]=0x83;buf[3]=31;buf[4]=2;buf[5]=1;buf[7]=27;
    copy(buf+8,"IdeaForg",8);copy(buf+16,d->serial,19);n=35;
   }
   else{status=1;sense(d,5,0x24);break;}
  }else if(c[2]!=0){status=1;sense(d,5,0x24);break;}
  else{buf[1]=0x80;buf[2]=5;buf[3]=2;buf[4]=31;copy(buf+8,"IdeaForg",8);copy(buf+16,"Cinemood SD RO  ",16);copy(buf+32,"0001",4);n=36;}
  n=min(n,be16(c+3));break;
 case 0x1a: /* MODE SENSE(6), WP=1 */
 case 0x5a: /* MODE SENSE(10), WP=1 */
  /* Only the standard caching page (WCE=0), and no block descriptors. */
  if((c[2]&0x3f)!=0x3f&&(c[2]&0x3f)!=8&& (c[2]&0x3f)!=0){status=1;sense(d,5,0x24);break;}
  n=op==0x1a?4:8;
  if((c[2]&0x3f)!=0){buf[n]=8;buf[n+1]=18;n+=20;}
  if(op==0x1a){buf[0]=(uint8_t)(n-1);buf[2]=0x80;alloc=c[4];}
  else {buf[0]=(uint8_t)((n-2)>>8);buf[1]=(uint8_t)(n-2);buf[3]=0x80;alloc=be16(c+7);}
  n=min(n,alloc);break;
 case 0x23: /* READ FORMAT CAPACITIES */
  buf[3]=8;putbe(buf+4,d->blocks);buf[8]=2;buf[10]=2;n=min(12,be16(c+7));break;
 case 0x25: /* READ CAPACITY(10) */
  putbe(buf,d->blocks-1);putbe(buf+4,512);n=8;break;
 case 0x9e: /* READ CAPACITY(16) */
  if((c[1]&31)!=0x10){status=1;sense(d,5,0x24);break;}
  putbe(buf+4,d->blocks-1);putbe(buf+8,512);n=min(32,be32(c+10));break;
 case 0x08: /* READ(6) */
  lba=((uint32_t)(c[1]&31)<<16)|be16(c+2);count=c[4]?c[4]:256;readcmd=1;break;
 case 0x28: /* READ(10) */
  lba=be32(c+2);count=be16(c+7);readcmd=1;break;
 case 0xa8: /* READ(12) */
  lba=be32(c+2);count=be32(c+6);readcmd=1;break;
 case 0x88: /* READ(16), this preview supports 32-bit LBA */
  if(be32(c+2)){status=1;sense(d,5,0x21);break;}
  lba=be32(c+6);count=be32(c+10);readcmd=1;break;
 default:status=1;sense(d,5,0x20);break;
 }
 if(readcmd&&!status){
  if(count&&(lba>=d->blocks||count>d->blocks-lba)){status=1;sense(d,5,0x21);}
  else if(count>CFT_MAX_TRANSFER/512u||host!=count*512u||(host&&!in)){status=2;sense(d,5,0x24);}
  else for(uint32_t i=0;i<count;){
   uint32_t k=1;
   if(io->read(lba+i,k,cft_batch)){status=1;sense(d,3,0x11);break;}
   if(io->send(cft_batch,k*512u))return -1;
   sent+=k*512u;wire=sent;i+=k;
  }
 }else if(!status&&n){
  if(!host||!in){status=2;sense(d,5,0x24);}
  else{
   if(host<n){status=2;sense(d,5,0x24);}
   n=min(n,host);
   sent=n;wire=n;
   /* BOT permits padding Hi > Di up to the host length, with residue
    * describing relevant bytes. Combine it in one transfer (no early short
    * packet). Limit padding to small successful metadata responses. */
   if(!status&&host<=sizeof(buf)&&n<host){zero(buf+n,host-n);wire=host;}
   if(wire&&io->send(buf,wire))return -1;
  }
 }
 if(!in&&host){
  /* Reject or discard the host's data phase. NEVER forward it to SD. */
  while(consumed<host){unsigned k=min(sizeof(buf),host-consumed);if(io->recv(buf,k))return -1;consumed+=k;}
  if(!status){status=2;sense(d,5,0x24);}
 }
 /* BOT cases 4/5/7/8: if fewer wire bytes than the host requested,
  * terminate with an IN halt; wait for CLEAR_FEATURE before sending CSW.
  * A zero-length packet alone is not the specified recovery. */
 if(in&&wire<host&&io->end_in())return -1;
 putle(csw,0x53425355);copy(csw+4,cbw+4,4);
 putle(csw+8,host-sent);csw[12]=status;
 if(io->send(csw,13))return -1;
 if(eject&&!status)d->eject=1;
 return status==2?1:0;
}
