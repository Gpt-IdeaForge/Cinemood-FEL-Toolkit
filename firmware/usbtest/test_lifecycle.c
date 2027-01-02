#include "bot.h"
#include "led.h"
#include "lifecycle.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
static void cbw(uint8_t*c,uint8_t op,unsigned len){
 memset(c,0,31);c[0]=0x55;c[1]=0x53;c[2]=0x42;c[3]=0x43;c[14]=len;c[15]=op;
}
int main(void){
 bot_t b;uint8_t c[31];
 bot_init(&b);bot_medium_external_rw(&b,32768,0);
 const char raw[8]={1,0x23,0x45,0x67,(char)0x89,(char)0xab,(char)0xcd,(char)0xef};
 bot_session(&b,raw);
 // The cookie is live state, not the USB descriptor. A read cannot eject.
 cbw(c,0xc1,6);memcpy(c+16,"CFT",3);c[8]=12;c[12]=0x80;
 assert(!bot_plan(&b,c,31)&&!b.status&&!b.eject&&!b.flush&&b.actual==12);
 assert(!memcmp(b.data,"CFT1",4)&&!memcmp(b.data+4,b.exit_cookie,8));
 c[12]=0;assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);
 c[12]=0x80;c[8]=11;assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);
 cbw(c,0x1b,6);c[19]=2;
 assert(!bot_plan(&b,c,31)&&!b.status&&!b.eject&&b.flush);
 c[19]=0;assert(!bot_plan(&b,c,31)&&!b.status&&!b.eject&&b.flush);
 cbw(c,0x1e,6);c[19]=1;assert(!bot_plan(&b,c,31)&&b.prevent);
 cbw(c,0x1b,6);c[19]=2;assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);
 cbw(c,0xc0,16);memcpy(c+16,"CFT",3);
 uint8_t token[]={1,0x23,0x45,0x67,0x89,0xab,0xcd,0xef};memcpy(c+19,token,8);memcpy(c+27,"FEL",3);
 assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);
 b.prevent=0;assert(!bot_plan(&b,c,31)&&!b.status&&b.eject&&b.flush);
 c[19]^=1;assert(!bot_plan(&b,c,31)&&b.status&&!b.eject&&!b.flush);c[19]^=1;
 c[8]=1;assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);c[8]=0;
 b.unavailable=1;assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);b.unavailable=0;b.exit_enabled=0;
 assert(!bot_plan(&b,c,31)&&b.status&&!b.eject);
 assert(msc_link_action(0,0,0)==MSC_LINK_DETACH);
 assert(msc_link_action(1,1,0)==MSC_LINK_NONE);
 assert(msc_link_action(1,1,1)==MSC_LINK_ATTACH);
 assert(msc_link_action(0,1,0)==MSC_LINK_NONE);
 assert(msc_link_action(1,0,1)==MSC_LINK_NONE);
 assert(led_data(0x875,LED_WHITE)==0x805&&led_data(0x800,LED_PURPLE)==0x820);
 assert(led_color(LED_BLUE,0,1,1,0)==LED_RED);
 assert(led_color(LED_BLUE,1,0,1,0)==LED_PURPLE);
 assert(led_color(LED_BLUE,1,1,0,0)==LED_RED); // detached drain is still writing
 assert(led_color(LED_BLUE,0,0,0,1)==LED_YELLOW);
 assert(led_color(LED_WHITE,0,0,1,0)==LED_GREEN);
 assert(led_color(LED_WHITE,0,0,0,0)==LED_WHITE);
 puts("PASS: MSC STOP vs session-bound explicit exit, reconnect/flush gating, active-low LED, priority and activity states");
}
