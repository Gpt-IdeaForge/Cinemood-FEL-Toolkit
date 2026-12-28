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
 assert(!memcmp(b.data+8,"Idea    Forge USB Disk  ",24));assert(!memcmp(b.data+32,"0504",4));assert(b.csw[8]==60&&b.csw[4]==0x42);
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
int main(void){
 for(unsigned shift=0;shift<4;shift++)run(shift);
 puts("Synthetic disk BOT tests passed at offsets 0,1,2,3 (capacity, reads, data, write protection)");
}
