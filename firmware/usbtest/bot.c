#include "bot.h"
static uint32_t le(const uint8_t*p){return (uint32_t)p[0]|((uint32_t)p[1]<<8)|((uint32_t)p[2]<<16)|((uint32_t)p[3]<<24);}
static void put(uint8_t*p,uint32_t v){for(unsigned i=0;i<4;i++){p[i]=(uint8_t)v;v>>=8;}}
static void zero(uint8_t*p,unsigned n){while(n--)*p++=0;}
static void copy(uint8_t*p,const char*s,unsigned n){while(n--)*p++=(uint8_t)*s++;}
static unsigned min(unsigned a,unsigned b){return a<b?a:b;}
static void fail(bot_t*b,uint8_t key,uint8_t asc){b->status=1;b->key=key;b->asc=asc;}
void bot_init(bot_t*b){zero((uint8_t*)b,sizeof(*b));}
int bot_plan(bot_t*b,const uint8_t*c,unsigned n){
 if(n!=31||le(c)!=0x43425355u||c[12]&0x7f||c[13]!=0||c[14]<1||c[14]>16)return -1;
 unsigned op=c[15],size=0,alloc=0;uint8_t *p=b->data;
 b->host=le(c+8);b->in=(c[12]&0x80)!=0;b->status=b->stall_in=b->stall_out=b->reset_after=0;b->wire=b->actual=0;zero(p,sizeof(b->data));
 unsigned required=(op>>5)==0?6:(op>>5)==1||(op>>5)==2?10:(op>>5)==4?16:(op>>5)==5?12:1;
 if(c[14]<required){fail(b,5,0x24);}
 else switch(op){
 case 0x12: /* INQUIRY: direct-access, removable, SPC-2, no medium required. */
  alloc=c[19]; if(c[16]&1){
   if(c[17]==0){p[1]=0;p[3]=1;p[4]=0;size=5;}
   else {fail(b,5,0x24);break;}
  }else if(c[17]!=0){fail(b,5,0x24);break;}
  else{p[1]=0x80;p[2]=4;p[3]=2;p[4]=31;copy(p+8,CFT_SCSI_VENDOR,8);copy(p+16,CFT_SCSI_PRODUCT,16);copy(p+32,"0401",4);size=36;}
  size=min(size,alloc);break;
 case 0x03: /* REQUEST SENSE (fixed format) */
  p[0]=0x70;p[2]=b->key;p[7]=10;p[12]=b->asc;size=min(18,c[19]);b->key=b->asc=0;break;
 case 0x1b:case 0x1e: /* START/STOP and PREVENT/ALLOW; no action in stage 1. */
  break;
 case 0x1a: /* MODE SENSE(6), write protected, no pages */
  if((c[17]&63)!=0x3f&&(c[17]&63)!=0){fail(b,5,0x24);break;}
  p[0]=3;p[2]=0x80;size=min(4,c[19]);break;
 case 0x5a: /* MODE SENSE(10) */
  if((c[17]&63)!=0x3f&&(c[17]&63)!=0){fail(b,5,0x24);break;}
  p[1]=6;p[3]=0x80;size=min(8,((unsigned)c[22]<<8)|c[23]);break;
 case 0x00:case 0x23:case 0x25:case 0x9e:case 0x08:case 0x28:case 0xa8:case 0x88:case 0x35: /* no medium */
  fail(b,2,0x3a);break;
 case 0x0a:case 0x2a:case 0xaa:case 0x8a:case 0x15:case 0x55:case 0x04:
  fail(b,7,0x27);break;
 default:fail(b,5,0x20);break;
 }
 // BOT phase handling: no backend, so host OUT data is never accepted.
 if(size){
  if(!b->host||!b->in){b->status=2;b->reset_after=1;}
  else{
   b->actual=min(size,b->host);b->wire=b->actual;
   if(b->host<size){b->status=2;b->reset_after=1;}
   // BOT permits padding Hi > Di. Only a modest metadata response is
   // padded; long requests terminate in a STALL and carry the residue.
   else if(b->host<=4096)b->wire=b->host;
  }
 }
 if(b->in&&b->wire<b->host)b->stall_in=1;
 if(!b->in&&b->host)b->stall_out=1;
 put(b->csw,0x53425355u);put(b->csw+4,le(c+4));put(b->csw+8,b->host-b->actual);b->csw[12]=b->status;
 return 0;
}
