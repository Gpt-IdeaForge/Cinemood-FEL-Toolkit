#include "bot.h"
/* CBWs contain unaligned SCSI fields. BootROM may enforce strict alignment. */
#if defined(__arm__) && defined(__ARM_FEATURE_UNALIGNED)
#error "USB BOT firmware requires -mno-unaligned-access"
#endif
static uint32_t le(const volatile uint8_t*p){return (uint32_t)p[0]|((uint32_t)p[1]<<8)|((uint32_t)p[2]<<16)|((uint32_t)p[3]<<24);}
static uint32_t be(const volatile uint8_t*p){return ((uint32_t)p[0]<<24)|((uint32_t)p[1]<<16)|((uint32_t)p[2]<<8)|p[3];}
static unsigned be16(const volatile uint8_t*p){return ((unsigned)p[0]<<8)|p[1];}
static void put(volatile uint8_t*p,uint32_t v){for(unsigned i=0;i<4;i++){p[i]=(uint8_t)v;v>>=8;}}
static void putbe(volatile uint8_t*p,uint32_t v){for(unsigned i=4;i;i--){p[i-1]=(uint8_t)v;v>>=8;}}
static void zero(uint8_t*p,unsigned n){while(n--)*p++=0;}
static void copy(uint8_t*p,const char*s,unsigned n){while(n--)*p++=(uint8_t)*s++;}
static unsigned min(unsigned a,unsigned b){return a<b?a:b;}
static void fail(bot_t*b,uint8_t key,uint8_t asc){b->status=1;b->key=key;b->asc=asc;}
void bot_init(bot_t*b){zero((uint8_t*)b,sizeof(*b));b->blocks=CFT_DISK_BLOCKS;}
/* Session cookie is the full eight-byte random suffix of the USB serial.
 * It selects the current session, not an authentication secret. */
void bot_session(bot_t*b,const volatile char*s){
 if(s[0]!='C'||s[1]!='4'||s[2]!='T')return;
 for(unsigned i=0;i<16;i++){
  unsigned c=(uint8_t)s[3+i],v;
  if(c>='0'&&c<='9')v=c-'0';else if(c>='A'&&c<='F')v=c-'A'+10;else return;
  b->exit_cookie[i/2]=(uint8_t)((i&1)?b->exit_cookie[i/2]|v:v<<4);
 }
 b->exit_enabled=1;
}
void bot_medium(bot_t*b,const uint8_t*m,uint32_t blocks){b->medium=m;b->writable=0;b->blocks=blocks;b->external=b->unavailable=b->external_rw=0;}
void bot_medium_external(bot_t*b,uint32_t blocks,unsigned unavailable){bot_medium(b,0,blocks);b->external=1;b->unavailable=unavailable!=0;}
void bot_medium_external_rw(bot_t*b,uint32_t blocks,unsigned unavailable){bot_medium_external(b,blocks,unavailable);b->external_rw=1;}
static unsigned can_write(const bot_t*b){return b->writable||b->external_rw;}
void bot_write_failed(bot_t*b,uint32_t received,uint32_t committed){
 if(received>b->host||committed>received)committed=received=0;
 fail(b,3,0x0c);b->actual=committed;b->wire=received;b->write_blocks=0;b->stall_out=received<b->host;b->unavailable=1;
 put(b->csw+8,b->host-committed);b->csw[12]=1;
}
void bot_read_failed(bot_t*b,uint32_t sent){
 if(sent>b->wire)sent=0;
 fail(b,3,0x11);b->actual=b->wire=sent;b->read_blocks=0;b->stall_in=sent<b->host;b->unavailable=1;
 put(b->csw+8,b->host-sent);b->csw[12]=1;
}
void bot_medium_rw(bot_t*b,uint8_t*m,uint32_t blocks){bot_medium(b,m,blocks);b->writable=m;}
uint8_t *bot_write_payload(const bot_t*b,uint32_t off,uint32_t n){
 if(!b->writable||!b->write_blocks||off>b->actual||n>b->actual-off)return 0;
 return b->writable+b->read_lba*512u+off;
}
const uint8_t *bot_payload(const bot_t*b,uint32_t off,uint32_t n){if(!b->medium||!b->read_blocks||off>b->actual||n>b->actual-off)return 0;return b->medium+b->read_lba*512u+off;}
static uint32_t plan_read(bot_t*b,uint32_t high,uint32_t lba,uint32_t blocks){
 if(b->unavailable){fail(b,2,0x04);return 0;}
 if(!blocks){if(b->host){b->status=2;b->reset_after=1;}return 0;}
 // Check before multiplying, never wrap the LBA or expose physical memory.
 if(high||lba>=b->blocks||blocks>b->blocks-lba){fail(b,5,0x21);return 0;}
 if(blocks>UINT32_MAX/CFT_DISK_BLOCK_SIZE){fail(b,5,0x24);return 0;}
 b->read_lba=lba;b->read_blocks=1;
 return blocks*CFT_DISK_BLOCK_SIZE;
}
static uint32_t plan_write(bot_t*b,uint32_t high,uint32_t lba,uint32_t blocks){
 if(!can_write(b)){fail(b,7,0x27);return 0;}
 if(b->unavailable){fail(b,2,0x04);return 0;}
 if(!blocks){if(b->host){b->status=2;b->reset_after=1;}return 0;}
 if(high||lba>=b->blocks||blocks>b->blocks-lba){fail(b,5,0x21);return 0;}
 if(blocks>UINT32_MAX/CFT_DISK_BLOCK_SIZE){fail(b,5,0x24);return 0;}
 b->read_lba=lba;b->write_blocks=1;
 return blocks*CFT_DISK_BLOCK_SIZE;
}
uint8_t bot_byte(const bot_t*b,uint32_t offset){
 if(offset>=b->actual)return 0; // metadata padding, never overread
 if(!b->read_blocks)return offset<sizeof(b->data)?b->data[offset]:0;
 if(b->external)return 0; // external reads must go through the checked SD backend
 if(b->medium)return b->medium[b->read_lba*512u+offset];
 #ifdef CFT_TERMINAL_MSC
 return 0; // terminal firmware has no synthetic medium
 #else
 uint32_t lba=b->read_lba+(offset>>9);
 unsigned pos=offset&511u;
 // Sparse immutable pattern; everything else, including MBR, is zero.
 // No address supplied by the host is used as a physical memory pointer.
 if(lba==CFT_TEST_LBA&&pos<sizeof(CFT_TEST_MARKER)-1)return (uint8_t)CFT_TEST_MARKER[pos];
 if(lba==b->blocks-1&&pos<sizeof(CFT_LAST_MARKER)-1)return (uint8_t)CFT_LAST_MARKER[pos];
 return 0;
 #endif
}
static unsigned mode_sense(bot_t*b,const uint8_t*c,unsigned ten){
 uint8_t*p=b->data;
 unsigned h=ten?8:4,size=h,page=c[17]&63;
 if(c[18]!=0||(page!=0&&page!=8&&page!=0x3f)){fail(b,5,0x24);return 0;}
 // SD RW advertises volatile WCE and supports FUA. No changeable cache bits.
 if(page==8||page==0x3f){p[h]=8;p[h+1]=0x12;if(b->external_rw&&(c[17]&0xc0u)!=0x40u)p[h+2]=4;size+=20;}
 if(ten){p[1]=(uint8_t)(size-2);p[3]=can_write(b)?(b->external_rw?0x10:0):0x80;return min(size,be16(c+22));}
 p[0]=(uint8_t)(size-1);p[2]=can_write(b)?(b->external_rw?0x10:0):0x80;return min(size,c[19]);
}
int bot_plan(bot_t*b,const uint8_t*c,unsigned n){
 if(n!=31||le(c)!=0x43425355u||c[12]&0x7f||c[13]!=0||c[14]<1||c[14]>16)return -1;
 unsigned op=c[15],size=0,alloc=0;uint8_t *p=b->data;
 b->host=le(c+8);b->in=(c[12]&0x80)!=0;b->status=b->stall_in=b->stall_out=b->reset_after=b->read_blocks=b->write_blocks=b->eject=b->fua=b->flush=0;b->wire=b->actual=b->read_lba=0;zero(p,sizeof(b->data));
 unsigned required=(op>>5)==0?6:(op>>5)==1||(op>>5)==2?10:(op>>5)==4?16:(op>>5)==5?12:1;
 if(c[14]<required){fail(b,5,0x24);}
 else switch(op){
 case 0x12: /* INQUIRY: stable direct-access, removable, SPC-2 identity. */
  alloc=c[19]; if(c[16]&1){
   if(c[17]==0){p[1]=0;p[3]=1;p[4]=0;size=5;}
   else {fail(b,5,0x24);break;}
  }else if(c[17]!=0){fail(b,5,0x24);break;}
  else{p[1]=0x80;p[2]=4;p[3]=2;p[4]=31;copy(p+8,CFT_SCSI_VENDOR,8);copy(p+16,CFT_SCSI_PRODUCT,16);copy(p+32,"0703",4);size=36;}
  size=min(size,alloc);break;
 case 0x03: /* REQUEST SENSE (fixed format) */
  p[0]=0x70;p[2]=b->key;p[7]=10;p[12]=b->asc;size=min(18,c[19]);b->key=b->asc=0;break;
 case 0x1b:
  /* Ordinary STOP/LoEj flushes but never destroys the MSC session.
   * The card is still physically present, and a new host can enumerate it. */
  if(b->host||(c[16]&~1u)||c[17]||c[18]||(c[19]&~3u)||c[20]){fail(b,5,0x24);break;}
  if(b->unavailable){fail(b,b->external_rw?3:2,b->external_rw?0x0c:0x04);break;}
  if(c[19]==2&&b->prevent){fail(b,5,0x53);break;}
  if(!(c[19]&1))b->flush=b->external_rw;
  break;
 case 0xc0:
  // Explicit terminal request, separate from ordinary host safe removal.
  // CDB: C0 C F T <8 byte session cookie> F E L 00.
  if(c[14]!=16||b->host||!b->exit_enabled||c[16]!='C'||c[17]!='F'||c[18]!='T'||
     c[27]!='F'||c[28]!='E'||c[29]!='L'||c[30]){fail(b,5,0x24);break;}
  for(unsigned k=0;k<8;k++)if(c[19+k]!=b->exit_cookie[k]){fail(b,5,0x24);break;}
  if(b->status)break;
  if(b->prevent){fail(b,5,0x53);break;}
  if(b->unavailable){fail(b,3,0x0c);break;}
  b->eject=1;b->flush=b->external_rw;break;
 case 0x00:
  if(b->host)fail(b,5,0x24);
  else if(b->unavailable)fail(b,2,0x04);
  break;
 case 0x1e:
  if(b->host||c[16]||c[17]||c[18]||c[19]>1||c[20])fail(b,5,0x24);else b->prevent=c[19];
  break;
 case 0x35:case 0x91: // Stronger than IMMED/range requests: drain all dirty banks.
  if(b->unavailable)fail(b,3,0x0c);
  else if(b->host)fail(b,5,0x24);
  else b->flush=b->external_rw;
  break;
 case 0x1a:size=mode_sense(b,c,0);break;
 case 0x5a:size=mode_sense(b,c,1);break;
 case 0x23: // READ FORMAT CAPACITIES
  p[3]=8;putbe(p+4,b->blocks);p[8]=2;p[10]=2;
  size=min(12,be16(c+22));break;
 case 0x25: // READ CAPACITY(10): last LBA, not block count
  if(be(c+17)&&!(c[23]&1)){fail(b,5,0x24);break;}
  if(be(c+17)>=b->blocks){fail(b,5,0x21);break;}
  putbe(p,b->blocks-1);putbe(p+4,CFT_DISK_BLOCK_SIZE);size=8;break;
 case 0x9e: // SERVICE ACTION IN(16), READ CAPACITY(16)
  if((c[16]&31)!=0x10){fail(b,5,0x24);break;}
  if(be(c+17)||be(c+21)>=b->blocks){fail(b,5,0x21);break;}
  putbe(p+4,b->blocks-1);putbe(p+8,CFT_DISK_BLOCK_SIZE);
  size=min(32,be(c+25));break;
 case 0x08: // READ(6), transfer length zero means 256 blocks
  size=plan_read(b,0,((uint32_t)(c[16]&31)<<16)|((uint32_t)c[17]<<8)|c[18],c[19]?c[19]:256u);break;
 case 0x28: // READ(10)
  size=plan_read(b,0,be(c+17),be16(c+22));break;
 case 0xa8: // READ(12)
  size=plan_read(b,0,be(c+17),be(c+21));break;
 case 0x88: // READ(16), high 32 bits must be zero
  size=plan_read(b,be(c+17),be(c+21),be(c+25));break;
 case 0x2f:case 0x8f: // VERIFY without host comparison: range-check only
  if(b->external){fail(b,5,0x20);break;} // no false success for real-medium VERIFY
  if(c[16]&6){fail(b,5,0x24);break;}
  (void)plan_read(b,op==0x8f?be(c+17):0,be(c+(op==0x8f?21:17)),op==0x8f?be(c+25):be16(c+22));
  b->read_blocks=0;break;
 case 0x0a:
  size=plan_write(b,0,((uint32_t)(c[16]&31)<<16)|((uint32_t)c[17]<<8)|c[18],c[19]?c[19]:256u);break;
 case 0x2a:size=plan_write(b,0,be(c+17),be16(c+22));break;
 case 0xaa:size=plan_write(b,0,be(c+17),be(c+21));break;
 case 0x8a:size=plan_write(b,be(c+17),be(c+21),be(c+25));break;
 case 0x15:case 0x55:case 0x04:case 0x41:case 0x93:case 0x42:
  if(can_write(b))fail(b,5,0x20);else fail(b,7,0x27);break; // unsupported mutation, never touch medium
 default:fail(b,5,0x20);break;
 }
 // Accept writes ONLY with an exact direction/length match. A malformed
 // CBW must never receive a writable pointer or modify memory.
 if(b->write_blocks){
  if(b->in||b->host!=size){b->write_blocks=0;b->status=2;b->reset_after=1;}
  else{b->actual=size;b->wire=size;if(b->external_rw&&op!=0x0a)b->fua=(c[16]&8u)!=0;}
 }else if(size){
  if(!b->host||!b->in){b->status=2;b->reset_after=1;}
  else{
   b->actual=min(size,b->host);b->wire=b->actual;
   if(b->host<size){b->status=2;b->reset_after=1;}
   else if(!b->read_blocks&&b->host<=4096)b->wire=b->host;
  }
 }
 // Never report successful completion of a command with no data phase
 // when the CBW announces data. Keep existing failure/phase-error sense.
 if(!size&&b->host&&!b->status)fail(b,5,0x24);
 if(b->status){b->eject=0;b->flush=0;}
 if(b->in&&b->wire<b->host)b->stall_in=1;
 if(!b->in&&b->host&&!b->write_blocks)b->stall_out=1;
 put(b->csw,0x53425355u);put(b->csw+4,le(c+4));put(b->csw+8,b->host-b->actual);b->csw[12]=b->status;
 return 0;
}
