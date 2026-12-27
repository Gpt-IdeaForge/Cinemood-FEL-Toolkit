#include "bot.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
static void cbw(uint8_t*c,unsigned op,unsigned h,unsigned in,unsigned len){
 memset(c,0,31);memcpy(c,"USBC",4);c[4]=0x42;c[8]=(uint8_t)h;c[9]=(uint8_t)(h>>8);c[12]=in?0x80:0;c[14]=(uint8_t)len;c[15]=(uint8_t)op;
}
int main(void){
 bot_t b;uint8_t c[31];bot_init(&b);
 cbw(c,0x12,96,1,6);c[19]=96;assert(!bot_plan(&b,c,31));assert(b.actual==36&&b.wire==96&&!b.status&&!b.stall_in);
 assert(!memcmp(b.data+8,"Idea    Forge USB Disk  ",24));assert(!memcmp(b.data+32,"0402",4));assert(b.csw[8]==60&&b.csw[4]==0x42);
 cbw(c,0,0,0,6);assert(!bot_plan(&b,c,31));assert(b.status==1&&b.key==2&&b.asc==0x3a&&!b.stall_in);
 cbw(c,3,18,1,6);c[19]=18;assert(!bot_plan(&b,c,31));assert(b.data[2]==2&&b.data[12]==0x3a&&!b.status);
 cbw(c,0x25,8,1,10);assert(!bot_plan(&b,c,31));assert(b.stall_in&&b.csw[8]==8&&b.status==1);
 cbw(c,0x2a,512,0,10);assert(!bot_plan(&b,c,31));assert(b.stall_out&&b.key==7&&b.asc==0x27);
 cbw(c,0x1b,0,0,6);c[19]=2;assert(!bot_plan(&b,c,31));assert(!b.status);
 cbw(c,0x12,10,1,6);c[19]=36;assert(!bot_plan(&b,c,31));assert(b.status==2&&b.reset_after);
 c[0]=0;assert(bot_plan(&b,c,31)==-1);assert(bot_plan(&b,c,30)==-1);
 puts("USB-only BOT tests passed");
}
