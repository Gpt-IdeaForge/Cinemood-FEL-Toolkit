#include "bot.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
static void cbw(uint8_t*c,unsigned op,uint32_t h,unsigned in,unsigned len){
 memset(c,0,31);memcpy(c,"USBC",4);c[4]=0x42;
 for(unsigned i=0;i<4;i++){c[8+i]=(uint8_t)h;h>>=8;}
 c[12]=in?0x80:0;c[14]=(uint8_t)len;c[15]=(uint8_t)op;
}
static void putbe(uint8_t*p,uint32_t v){for(unsigned i=4;i;i--){p[i-1]=(uint8_t)v;v>>=8;}}
static uint32_t le(const uint8_t*p){return (uint32_t)p[0]|((uint32_t)p[1]<<8)|((uint32_t)p[2]<<16)|((uint32_t)p[3]<<24);}
static uint32_t be(const uint8_t*p){return ((uint32_t)p[0]<<24)|((uint32_t)p[1]<<16)|((uint32_t)p[2]<<8)|p[3];}
static void read10(uint8_t*c,uint32_t lba,unsigned blocks,uint32_t host,unsigned in){
 cbw(c,0x28,host,in,10);putbe(c+17,lba);c[22]=(uint8_t)(blocks>>8);c[23]=(uint8_t)blocks;
}
static void good_read(bot_t*b,uint8_t*c,uint32_t bytes){
 assert(!bot_plan(b,c,31));
 assert(!b->status&&!b->stall_in&&!b->stall_out&&b->read_blocks&&b->actual==bytes&&b->wire==bytes&&le(b->csw+8)==0);
}
static void zeros(const bot_t*b,uint32_t start,uint32_t count){
 for(uint32_t i=0;i<count;i++)assert(bot_byte(b,start+i)==0);
}
static void marker(const bot_t*b,uint32_t start,const char*expected){
 unsigned n=(unsigned)strlen(expected);
 for(unsigned i=0;i<n;i++)assert(bot_byte(b,start+i)==(uint8_t)expected[i]);
 zeros(b,start+n,512u-n);
}
static void run(unsigned shift){
 bot_t b;_Alignas(4) uint8_t storage[34];uint8_t *c=storage+shift;bot_init(&b);
 cbw(c,0x12,96,1,6);c[19]=96;assert(!bot_plan(&b,c,31));assert(b.actual==36&&b.wire==96&&!b.status&&!b.stall_in);
 assert(!memcmp(b.data+8,"Idea    Forge USB Disk  ",24));assert(!memcmp(b.data+32,"0703",4));assert(b.csw[8]==60&&b.csw[4]==0x42);
 zeros(&b,36,60);
 cbw(c,0,0,0,6);assert(!bot_plan(&b,c,31));assert(!b.status&&!b.stall_in);
 cbw(c,0x25,8,1,10);assert(!bot_plan(&b,c,31));assert(!b.status&&b.actual==8&&b.wire==8&&be(b.data)==CFT_DISK_BLOCKS-1&&be(b.data+4)==512);
 cbw(c,0x9e,32,1,16);c[16]=0x10;putbe(c+25,32);assert(!bot_plan(&b,c,31));assert(!b.status&&b.actual==32&&be(b.data)==0&&be(b.data+4)==CFT_DISK_BLOCKS-1&&be(b.data+8)==512);
 cbw(c,0x23,12,1,10);c[23]=12;assert(!bot_plan(&b,c,31));assert(!b.status&&b.actual==12&&b.data[3]==8&&be(b.data+4)==CFT_DISK_BLOCKS&&b.data[8]==2&&b.data[9]==0&&b.data[10]==2&&b.data[11]==0);
 cbw(c,0x1a,24,1,6);c[17]=0x3f;c[19]=24;assert(!bot_plan(&b,c,31));assert(!b.status&&b.data[2]==0x80&&b.data[4]==8&&b.data[6]==0);
 cbw(c,0x5a,28,1,10);c[17]=8;c[23]=28;assert(!bot_plan(&b,c,31));assert(!b.status&&b.data[3]==0x80&&b.data[8]==8&&b.data[10]==0);
 // Read MBR (blank), a multi-block range crossing the marker, and last LBA.
 read10(c,0,1,512,1);good_read(&b,c,512);zeros(&b,0,512);
 read10(c,15,3,1536,1);good_read(&b,c,1536);zeros(&b,0,512);marker(&b,512,CFT_TEST_MARKER);zeros(&b,1024,512);
 read10(c,CFT_DISK_BLOCKS-1,1,512,1);good_read(&b,c,512);marker(&b,0,CFT_LAST_MARKER);
 // 512-byte logical blocks are generated, not read from a pointer.
 cbw(c,0x08,512,1,6);c[18]=16;c[19]=1;good_read(&b,c,512);marker(&b,0,CFT_TEST_MARKER);
 cbw(c,0x08,256u*512,1,6);good_read(&b,c,256u*512);marker(&b,16u*512,CFT_TEST_MARKER);
 cbw(c,0xa8,512,1,12);putbe(c+17,16);putbe(c+21,1);good_read(&b,c,512);marker(&b,0,CFT_TEST_MARKER);
 cbw(c,0x88,512,1,16);putbe(c+21,CFT_DISK_BLOCKS-1);putbe(c+25,1);good_read(&b,c,512);marker(&b,0,CFT_LAST_MARKER);
 // Out-of-range and overflow cases never reach the backend.
 read10(c,CFT_DISK_BLOCKS-1,2,1024,1);assert(!bot_plan(&b,c,31));assert(b.status==1&&b.key==5&&b.asc==0x21&&!b.read_blocks&&b.stall_in&&le(b.csw+8)==1024);
 cbw(c,0x88,512,1,16);putbe(c+17,1);putbe(c+25,1);assert(!bot_plan(&b,c,31));assert(b.status==1&&b.asc==0x21&&!b.read_blocks);
 cbw(c,0xa8,512,1,12);putbe(c+21,0xffffffff);assert(!bot_plan(&b,c,31));assert(b.status==1&&b.asc==0x21&&!b.read_blocks);
 read10(c,0,0,0,0);assert(!bot_plan(&b,c,31));assert(!b.status&&!b.actual&&!b.read_blocks);
 // BOT mismatches: no padding block data, no out-of-bounds metadata, phase errors.
 read10(c,0,1,1024,1);assert(!bot_plan(&b,c,31));assert(b.wire==512&&b.actual==512&&b.stall_in&&le(b.csw+8)==512);
 read10(c,0,1,64,1);assert(!bot_plan(&b,c,31));assert(b.status==2&&b.reset_after&&b.wire==64);
 read10(c,0,1,512,0);assert(!bot_plan(&b,c,31));assert(b.status==2&&b.reset_after&&b.stall_out&&!b.wire);
 // All write opcodes reject writes. Sense reports DATA PROTECT / WRITE PROTECTED.
 const unsigned write_ops[]={0x0a,0x2a,0xaa,0x8a,0x15,0x55,0x04,0x41,0x93,0x42};
 for(unsigned i=0;i<sizeof(write_ops)/sizeof(write_ops[0]);i++){
  cbw(c,write_ops[i],512,0,16);assert(!bot_plan(&b,c,31));assert(b.stall_out&&b.status==1&&b.key==7&&b.asc==0x27&&!b.read_blocks&&!b.actual&&le(b.csw+8)==512);
  cbw(c,3,18,1,6);c[19]=18;assert(!bot_plan(&b,c,31));assert(b.data[2]==7&&b.data[12]==0x27&&!b.status);
 }
 read10(c,16,1,512,1);good_read(&b,c,512);marker(&b,0,CFT_TEST_MARKER);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&b,c,31));assert(!b.status);
 cbw(c,0x12,10,1,6);c[19]=36;assert(!bot_plan(&b,c,31));assert(b.status==2&&b.reset_after);
 c[0]=0;assert(bot_plan(&b,c,31)==-1);assert(bot_plan(&b,c,30)==-1);
 // Full-capacity read, all 16 MiB, no added allocation.
 read10(c,0,CFT_DISK_BLOCKS,CFT_DISK_BLOCKS*512,1);good_read(&b,c,CFT_DISK_BLOCKS*512);
 zeros(&b,0,16u*512);marker(&b,16u*512,CFT_TEST_MARKER);
 zeros(&b,17u*512,(CFT_DISK_BLOCKS-18u)*512);marker(&b,(CFT_DISK_BLOCKS-1u)*512,CFT_LAST_MARKER);
}
static void writable(void){
 uint8_t bytes[6*512];memset(bytes,0x7d,sizeof(bytes));
 uint8_t *m=bytes+512;bot_t b;uint8_t c[31];
 bot_init(&b);bot_medium_rw(&b,m,4);
 cbw(c,0x1a,24,1,6);c[17]=0x3f;c[19]=24;
 assert(!bot_plan(&b,c,31)&&!b.status&&!(b.data[2]&0x80)&&!(b.data[6]&4));
 cbw(c,0x5a,28,1,10);c[17]=8;c[23]=28;
 assert(!bot_plan(&b,c,31)&&!b.status&&!(b.data[3]&0x80)&&!(b.data[10]&4));
 // Every supported write opcode targets exactly the checked range.
 unsigned ops[]={0x0a,0x2a,0xaa,0x8a},sizes[]={6,10,12,16};
 for(unsigned k=0;k<4;k++){
  cbw(c,ops[k],512,0,sizes[k]);
  if(k==0){c[18]=3;c[19]=1;}
  if(k==1){putbe(c+17,3);c[23]=1;}
  if(k==2){putbe(c+17,3);putbe(c+21,1);}
  if(k==3){putbe(c+21,3);putbe(c+25,1);}
  assert(!bot_plan(&b,c,31)&&!b.status&&!b.stall_out&&!b.stall_in&&b.write_blocks&&!b.read_blocks&&b.wire==512&&b.actual==512&&le(b.csw+8)==0);
  assert(bot_write_payload(&b,0,512)==m+3*512&&bot_write_payload(&b,508,4)==m+4*512-4);
  assert(!bot_payload(&b,0,512)&&!bot_write_payload(&b,1,512)&&!bot_write_payload(&b,513,0)&&!bot_write_payload(&b,0,513));
  memset(bot_write_payload(&b,0,512),0x30+k,512);
  read10(c,3,1,512,1);good_read(&b,c,512);assert(!b.write_blocks&&!bot_write_payload(&b,0,1)&&bot_byte(&b,511)==0x30+k);
 }
 // Malformed lengths, direction, LBA and unsupported commands cannot write.
 for(unsigned k=0;k<6;k++){
  unsigned h=k==0?256:k==1?1024:k==2?0:512;
  cbw(c,0x2a,h,k==3,10);putbe(c+17,k==4?4:3);c[23]=k==5?2:1;
  assert(!bot_plan(&b,c,31)&&b.status&&!b.write_blocks&&!bot_write_payload(&b,0,1)&&!b.actual&&!b.wire);
 }
 cbw(c,0x8a,512,0,16);putbe(c+17,1);putbe(c+25,1);
 assert(!bot_plan(&b,c,31)&&b.status==1&&!bot_write_payload(&b,0,512));
 cbw(c,0xaa,512,0,12);putbe(c+21,0xffffffff);
 assert(!bot_plan(&b,c,31)&&b.status==1&&!bot_write_payload(&b,0,512));
 cbw(c,0x2a,512,0,10);
 assert(!bot_plan(&b,c,31)&&b.status==2&&!bot_write_payload(&b,0,512));
 cbw(c,0x42,512,0,10);
 assert(!bot_plan(&b,c,31)&&b.status==1&&b.key==5&&!bot_write_payload(&b,0,512));
 cbw(c,0x35,0,0,10);assert(!bot_plan(&b,c,31)&&!b.status);
 bot_medium(&b,m,4);cbw(c,0x2a,512,0,10);c[23]=1;
 assert(!bot_plan(&b,c,31)&&b.key==7&&b.asc==0x27&&!bot_write_payload(&b,0,512));
 for(unsigned i=0;i<512;i++){assert(bytes[i]==0x7d&&bytes[5*512+i]==0x7d);}
 for(unsigned i=0;i<3*512;i++)assert(m[i]==0x7d);
 puts("RW BOT: all write opcodes, read-back, WP flags, length/range/overflow rejection and canaries passed");
}
int main(void){
 for(unsigned shift=0;shift<4;shift++)run(shift);
 writable();
 puts("Synthetic disk BOT tests passed at offsets 0,1,2,3 (capacity, reads, data, write protection)");
}
