#include "sdmedia.h"
#include "bot.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
static void be(uint8_t*p,uint32_t v){p[0]=(uint8_t)(v>>24);p[1]=(uint8_t)(v>>16);p[2]=(uint8_t)(v>>8);p[3]=(uint8_t)v;}
static uint32_t getbe(const uint8_t*p){return ((uint32_t)p[0]<<24)|((uint32_t)p[1]<<16)|((uint32_t)p[2]<<8)|p[3];}
static uint32_t le(const uint8_t*p){return ((uint32_t)p[3]<<24)|((uint32_t)p[2]<<16)|((uint32_t)p[1]<<8)|p[0];}
static void cbw(uint8_t*c,unsigned op,uint32_t n,unsigned in,unsigned len){
 memset(c,0,31);memcpy(c,"USBC",4);c[4]=42;for(unsigned i=0;i<4;i++){c[8+i]=(uint8_t)n;n>>=8;}c[12]=in?0x80:0;c[14]=(uint8_t)len;c[15]=(uint8_t)op;
}
int main(void){
 /* The two physical banks and descriptors fit the independently tested
  * 128 MiB DRAM region, do not overlap, and handle end-of-media clipping. */
 assert(SD_MSC_BUF0>=0x48000000u&&SD_MSC_BUF1+SD_MSC_WINDOW<=0x50000000u);
 assert(SD_MSC_BUF0+SD_MSC_WINDOW<=SD_MSC_BUF1&&SD_MSC_BUF1+SD_MSC_WINDOW<=SD_DESC);
 assert(sd_window_start(255)==0&&sd_window_start(256)==256&&sd_window_start(0xffffffffu)==0xffffff00u);
 assert(sd_window_blocks(1000,768,4096)==232&&sd_window_blocks(1000,1000,4096)==0&&sd_window_blocks(0xffffffffu,0xffffff00u,SD_MSC_WINDOW)==255);
 sd_slot s={768,232,0};assert(!sd_slot_contains(&s,768)&&!sd_slot_bytes(&s,768,0,512));
 s.ready=1;assert(sd_slot_contains(&s,999)&&!sd_slot_contains(&s,1000));
 assert(sd_slot_bytes(&s,999,448,512)==64&&sd_slot_bytes(&s,998,0,4096)==1024&&sd_slot_bytes(&s,999,512,512)==0);
 assert(sd_window_blocks(100000,0,512)==256);
 assert(sd_window_blocks(100000,0,65536)==256);
 assert(sd_window_blocks(100000,0,SD_MSC_WINDOW)==2048);
 assert(sd_window_blocks(100000,0,0xffffffffu)==2048);
 struct sd_desc d[SD_DESC_MAX+1];d[SD_DESC_MAX].flags=0x12345678;
 assert(sd_descriptors(d,SD_MSC_BUF0,SD_MSC_WINDOW)==32&&d[31].buf==SD_MSC_BUF0+31*SD_SEG);
 assert(sd_descriptors(d,SD_MSC_BUF1,512)==1&&d[0].buf==SD_MSC_BUF1);
 /* Physical 128 GB capacity, sector addressing past 4 GiB, RO sense,
  * range/overflow rejection and partial read failure are all independent
  * of a RAM disk pointer or 32-bit byte-address arithmetic. */
 bot_t b;uint8_t c[31];const uint32_t blocks=242999296;
 bot_init(&b);bot_medium_external(&b,blocks,0);
 cbw(c,0x25,8,1,10);assert(!bot_plan(&b,c,31)&&!b.status&&getbe(b.data)==blocks-1);
 cbw(c,0x9e,32,1,16);c[16]=0x10;be(c+25,32);assert(!bot_plan(&b,c,31)&&!b.status&&getbe(b.data+4)==blocks-1);
 cbw(c,0x1a,24,1,6);c[17]=0x3f;c[19]=24;assert(!bot_plan(&b,c,31)&&!b.status&&(b.data[2]&0x80));
 cbw(c,0x28,1024,1,10);be(c+17,blocks-2);c[23]=2;assert(!bot_plan(&b,c,31)&&!b.status&&b.read_lba==blocks-2&&b.wire==1024&&!bot_payload(&b,0,512));
 bot_read_failed(&b,512);assert(b.status==1&&b.key==3&&b.asc==0x11&&b.stall_in&&b.wire==512&&le(b.csw+8)==512&&b.csw[12]==1);
 cbw(c,0x03,18,1,6);c[19]=18;assert(!bot_plan(&b,c,31)&&b.data[2]==3&&b.data[12]==0x11);
 cbw(c,0,0,0,6);assert(!bot_plan(&b,c,31)&&b.status==1&&b.key==2);
 bot_medium_external(&b,blocks,0);
 cbw(c,0x28,1024,1,10);be(c+17,blocks-1);c[23]=2;assert(!bot_plan(&b,c,31)&&b.status==1&&b.asc==0x21&&!b.read_blocks);
 cbw(c,0xa8,512,1,12);be(c+21,0x800000u);assert(!bot_plan(&b,c,31)&&b.status==1&&b.asc==0x24&&!b.read_blocks);
 cbw(c,0x88,512,1,16);be(c+21,blocks-1);be(c+25,1);assert(!bot_plan(&b,c,31)&&!b.status&&b.read_lba==blocks-1);
 const unsigned writes[]={0x0a,0x2a,0xaa,0x8a,0x15,0x55,0x04,0x41,0x93,0x42,0x2e,0x8e,0xae,0x48};
 for(unsigned i=0;i<sizeof(writes)/sizeof(writes[0]);i++){
  cbw(c,writes[i],512,0,16);assert(!bot_plan(&b,c,31)&&b.status==1&&b.stall_out&&!b.write_blocks&&!bot_write_payload(&b,0,512));
 }
 cbw(c,0x2f,0,0,10);assert(!bot_plan(&b,c,31)&&b.status==1);
 /* External RW never maps a card LBA to a RAM pointer. Strict BOT
  * validation and a separate bounded staging window are used instead. */
 bot_medium_external_rw(&b,blocks,0);
 cbw(c,0x1a,24,1,6);c[17]=0x3f;c[19]=24;assert(!bot_plan(&b,c,31)&&b.data[2]==0x10&&b.data[6]==4);
 cbw(c,0x2a,1024,0,10);be(c+17,blocks-2);c[23]=2;assert(!bot_plan(&b,c,31)&&!b.status&&b.write_blocks&&b.read_lba==blocks-2&&!bot_write_payload(&b,0,512));
 assert(!b.fua);
 c[16]=8;assert(!bot_plan(&b,c,31)&&b.fua);
 bot_write_failed(&b,1024,512);assert(b.status==1&&b.key==3&&b.asc==0x0c&&!b.stall_out&&le(b.csw+8)==512&&b.csw[12]==1);
 cbw(c,0x35,0,0,10);assert(!bot_plan(&b,c,31)&&b.status==1&&!b.flush);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&b,c,31)&&b.status==1&&!b.eject&&!b.flush&&b.key==3&&b.asc==0x0c);
 cbw(c,0x1b,0,0,6);assert(!bot_plan(&b,c,31)&&b.status==1&&!b.eject&&!b.flush);
 bot_medium_external(&b,blocks,1);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&b,c,31)&&b.status==1&&!b.eject&&!b.flush);
 bot_medium_external_rw(&b,blocks,0);
 cbw(c,0x2a,512,0,10);be(c+17,blocks);c[23]=1;assert(!bot_plan(&b,c,31)&&b.status==1&&!b.write_blocks);
 cbw(c,0xaa,512,0,12);be(c+21,0x800000u);assert(!bot_plan(&b,c,31)&&b.status==1&&!b.write_blocks);
 cbw(c,0x2a,512,1,10);c[23]=1;assert(!bot_plan(&b,c,31)&&b.status==2&&!b.write_blocks);
 cbw(c,0x2a,1024,0,10);c[23]=1;assert(!bot_plan(&b,c,31)&&b.status==2&&!b.write_blocks);
 cbw(c,0x42,512,0,10);assert(!bot_plan(&b,c,31)&&b.status==1&&!b.write_blocks);
 bot_medium_external_rw(&b,blocks,0);
 cbw(c,0x35,0,0,10);assert(!bot_plan(&b,c,31)&&!b.status&&b.flush);
 cbw(c,0x91,0,0,16);assert(!bot_plan(&b,c,31)&&!b.status&&b.flush);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&b,c,31)&&!b.status&&b.flush&&!b.eject);
 // Malformed no-data commands must not succeed or trigger an action.
 for(unsigned in=0;in<2;in++){
  const unsigned ops[]={0,0x1b,0x1e,0x35,0x91};
  const unsigned lens[]={6,6,6,10,16};
  for(unsigned j=0;j<5;j++){
   cbw(c,ops[j],512,in,lens[j]);if(ops[j]==0x1b)c[19]=2;
   assert(!bot_plan(&b,c,31)&&b.status==1&&!b.eject&&!b.flush&&!b.wire&&le(b.csw+8)==512);
   assert(in?b.stall_in:b.stall_out);
  }
 }
 cbw(c,0x1b,0,0,6);c[18]=1;c[19]=2;
 assert(!bot_plan(&b,c,31)&&b.status==1&&!b.eject&&!b.flush);
 cbw(c,0x1a,24,1,6);c[17]=0x48;c[19]=24;assert(!bot_plan(&b,c,31)&&!b.status&&b.data[6]==0);
 bot_medium_external(&b,blocks,0);
 cbw(c,0x1a,24,1,6);c[17]=8;c[19]=24;assert(!bot_plan(&b,c,31)&&b.data[2]==0x80&&b.data[6]==0);
 cbw(c,0x35,0,0,10);assert(!bot_plan(&b,c,31)&&!b.flush&&!b.status);
 assert(SD_MSC_BUF1+SD_MSC_WINDOW<=SD_WRITE0&&SD_WRITE0+SD_WRITE_BYTES<=SD_WRITE1&&SD_WRITE1+SD_WRITE_BYTES<=SD_DESC);
 assert(sd_descriptors(d,SD_WRITE0,SD_WRITE_BYTES)==128);
 assert(sd_descriptors(d,SD_WRITE1,SD_WRITE_BYTES)==128);
 assert(d[127].buf==SD_WRITE1+127*SD_SEG&&d[127].next==0);
 assert(d[127].flags==(SD_OWN|SD_DESC_CHAIN|SD_DESC_LAST|SD_DESC_END));
 assert(d[126].next==SD_DESC+127*16&&d[128].flags==0x12345678);
 assert(!sd_descriptors(d,SD_WRITE1,SD_WRITE_BYTES+512));
 assert(sd_range(0,SD_WRITE_BYTES,8191)&&!sd_range(0,SD_WRITE_BYTES,8190));
 puts("PASS: physical SD RO/RW BOT, cache mode, FUA, flush, eject, 32-bit LBA, failure residue, DMA banks");
 return 0;
}
