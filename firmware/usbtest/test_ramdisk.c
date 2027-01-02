#include "ramdisk.h"
#include "bot.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static unsigned u16(const uint8_t*p){return p[0]|(unsigned)p[1]<<8;}
static uint32_t u32(const uint8_t*p){return u16(p)|(uint32_t)u16(p+2)<<16;}
static uint32_t randstep(uint32_t x){x^=x<<13;x^=x>>17;return x^(x<<5);}
static void cbw(uint8_t*c,uint8_t op,unsigned len,unsigned in,unsigned clen){
 memset(c,0,31);memcpy(c,"USBC",4);c[8]=len;c[9]=len>>8;c[10]=len>>16;c[11]=len>>24;c[12]=in?0x80:0;c[14]=clen;c[15]=op;
}
static void lba(uint8_t*c,uint32_t n){c[17]=n>>24;c[18]=n>>16;c[19]=n>>8;c[20]=n;}
static void check(unsigned blocks){
 unsigned sz=blocks*512u;
 uint8_t*d=malloc(sz);assert(d);memset(d,0xaa,sz);
 assert(!ramdisk_init(d,blocks-1,1,1));
 uint32_t seed=0x456789ab;
 assert(ramdisk_init(d,blocks,1,seed));
 uint8_t*b=d+512u*2048;
 assert(u16(d+510)==0xaa55&&d[450]==0x0c&&u32(d+454)==2048&&u32(d+458)==blocks-2048);
 assert(u16(b+11)==512&&b[13]==1&&b[16]==2&&u16(b+510)==0xaa55&&u32(b+44)==2);
 assert(memcmp(b,b+6*512,512)==0&&!memcmp(b+71,"Idea Forge ",11));
 unsigned fat=u32(b+36),data=2048+u16(b+14)+2*fat;
 uint8_t*f=b+512*u16(b+14),*root=d+512*data;
 assert(!memcmp(f,f+512*fat,512*fat));
 assert((blocks-data)>65525&&fat*128>=blocks-data+2);
 assert(!memcmp(root,"Idea Forge ",11)&&!memcmp(root+32,"README  TXT",11)&&!memcmp(root+64,"DOCS       ",11));
 assert(root[96]==0x41&&root[107]==0x0f&&!memcmp(root+128,"BENCHM~1BIN",11));
 assert(root[160]==0x41&&root[171]==0x0f&&!memcmp(root+192,"LARGEF~1BIN",11));
 assert(u32(root+128+28)==32u*1024*1024&&u32(root+192+28)==sz/2);
 assert(u32(f+6*4)==7&&u32(f+(6+65535)*4)==0x0fffffff);
 unsigned large=6+65536;
 assert(u32(f+large*4)==large+1&&u32(f+(large+blocks/2-1)*4)==0x0fffffff);
 assert(u32(b+512+488)==blocks-data-(4+65536+blocks/2));
 uint8_t *bench=d+512u*(data+4),*big=d+512u*(data+large-2);
 assert(u32(bench)==randstep(seed)&&u32(bench+4)==randstep(randstep(seed)));
 assert(memcmp(bench,big,4096)!=0&&u32(big+sz/2-4)!=0&&big+sz/2<=d+sz);
 bot_t bot;bot_init(&bot);bot_medium(&bot,d,blocks);
 uint8_t c[31];cbw(c,0x28,512,1,10);c[23]=1;
 assert(!bot_plan(&bot,c,31)&&!bot.status&&bot.wire==512&&bot_byte(&bot,510)==0x55&&bot_payload(&bot,0,512)==d);
 assert(!bot_payload(&bot,1,512));
 lba(c,blocks-1);assert(!bot_plan(&bot,c,31)&&!bot.status&&bot_payload(&bot,0,512)==d+sz-512);
 lba(c,blocks);assert(!bot_plan(&bot,c,31)&&bot.status==1&&!bot_payload(&bot,0,512));
 cbw(c,0x2a,512,0,10);c[23]=1;assert(!bot_plan(&bot,c,31)&&bot.key==7&&bot.asc==0x27);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&bot,c,31)&&!bot.eject&&!bot.status);
 c[19]=0;assert(!bot_plan(&bot,c,31)&&!bot.eject);
 c[19]=1;assert(!bot_plan(&bot,c,31)&&!bot.eject);
 c[19]=0x20;assert(!bot_plan(&bot,c,31)&&!bot.eject&&bot.status);
 bot_medium_rw(&bot,d,blocks);
 cbw(c,0x2a,512,0,10);c[23]=1;lba(c,blocks-1);
 assert(!bot_plan(&bot,c,31)&&!bot.status&&bot_write_payload(&bot,0,512)==d+sz-512);
 memset(bot_write_payload(&bot,0,512),0x5c,512);
 cbw(c,0x28,512,1,10);c[23]=1;lba(c,blocks-1);
 assert(!bot_plan(&bot,c,31)&&bot_byte(&bot,0)==0x5c&&bot_byte(&bot,511)==0x5c);
 cbw(c,0x2a,1024,0,10);c[23]=2;lba(c,blocks-1);
 assert(!bot_plan(&bot,c,31)&&bot.status==1&&!bot_write_payload(&bot,0,512));
 assert(ramdisk_init(d,blocks,0,seed));for(unsigned i=0;i<sz;i++)assert(!d[i]);
 free(d);printf("PASS: %u MiB FAT32, directory/file data, RAM BOT bounds, RO/RW, eject and blank disk\n",blocks/2048);
}
int main(void){check(262144);check(524288);check(1048576);check(RAM_MAX_BLOCKS);}
