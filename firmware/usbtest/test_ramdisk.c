#include "ramdisk.h"
#include "bot.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static unsigned u16(const uint8_t*p){return p[0]|(unsigned)p[1]<<8;}
static uint32_t u32(const uint8_t*p){return u16(p)|(uint32_t)u16(p+2)<<16;}
static void cbw(uint8_t*c,uint8_t op,unsigned len,unsigned in,unsigned clen){
 memset(c,0,31);memcpy(c,"USBC",4);c[8]=len;c[9]=len>>8;c[10]=len>>16;c[11]=len>>24;c[12]=in?0x80:0;c[14]=clen;c[15]=op;
}
int main(void){
 uint8_t*d=malloc(RAM_BYTES);assert(d);memset(d,0xaa,RAM_BYTES);
 assert(ramdisk_init(d,1));
 uint8_t*b=d+512u*2048;
 assert(u16(d+510)==0xaa55&&d[450]==0x0c&&u32(d+454)==2048&&u32(d+458)==RAM_BLOCKS-2048);
 assert(u16(b+11)==512&&b[13]==1&&b[16]==2&&u16(b+510)==0xaa55&&u32(b+44)==2);
 assert(memcmp(b,b+6*512,512)==0);
 unsigned fat=u32(b+36),data=2048+u16(b+14)+2*fat;
 uint8_t*f=b+512*u16(b+14),*root=d+512*data;
 assert(!memcmp(f,f+512*fat,512*fat));
 assert((RAM_BLOCKS-data)>65525&&fat*128>=RAM_BLOCKS-data+2);
 assert(!memcmp(root+32,"README  TXT",11)&&!memcmp(root+64,"DOCS       ",11));
 assert(root[96]==0x41&&root[107]==0x0f&&!memcmp(root+128,"BENCHMARBIN",11));
 assert(u32(root+128+28)==32u*1024*1024);
 assert(u32(f+6*4)==7&&u32(f+(6+65535)*4)==0x0fffffff);
 assert(u32(d+512*(data+4))==0x4973769b);
 bot_t bot;bot_init(&bot);bot_medium(&bot,d,RAM_BLOCKS);
 uint8_t c[31];cbw(c,0x28,512,1,10);c[23]=1;
 assert(!bot_plan(&bot,c,31)&&!bot.status&&bot.wire==512&&bot_byte(&bot,510)==0x55&&bot_payload(&bot,0,512)==d);
 assert(!bot_payload(&bot,1,512));
 cbw(c,0x28,512,1,10);c[18]=4;c[23]=1;assert(!bot_plan(&bot,c,31)&&bot.status==1&&!bot_payload(&bot,0,512));
 cbw(c,0x2a,512,0,10);c[23]=1;assert(!bot_plan(&bot,c,31)&&bot.key==7&&bot.asc==0x27);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&bot,c,31)&&bot.eject&&!bot.status);
 c[19]=0;assert(!bot_plan(&bot,c,31)&&!bot.eject);
 assert(ramdisk_init(d,0));for(unsigned i=0;i<RAM_BYTES;i++)assert(!d[i]);
 free(d);puts("PASS: FAT32, directory/file data, RAM BOT bounds, RO, eject and blank disk");
}
