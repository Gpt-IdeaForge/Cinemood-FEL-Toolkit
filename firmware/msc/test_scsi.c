#include "scsi.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
static uint8_t out[8192];
static unsigned used,stalls,reads,discarded;
static int fail_read,fail_csw;
static unsigned batches;
static uint32_t first_lba;
static int send_data(const uint8_t *p,uint32_t n){
 assert(n!=0);
 if(n==13&&fail_csw)return -1;
 assert(used+n<=sizeof(out));memcpy(out+used,p,n);used+=n;return 0;
}
static int recv_data(uint8_t *p,uint32_t n){memset(p,0xde,n);discarded+=n;return 0;}
static int read_data(uint32_t lba,uint32_t count,uint8_t *p){
 if(!reads)first_lba=lba;
 reads+=count;batches++;
 if(fail_read)return -1;
 assert(count&&count<=CFT_BATCH);
 for(unsigned i=0;i<count;i++)memset(p+i*512,(uint8_t)(lba+i),512);
 return 0;
}
static int end_in(void){stalls++;return 0;}
static io_t io={send_data,recv_data,read_data,64,end_in};
static disk_t d={.blocks=10000,.serial="CFT0123456789ABCDEF"};
static uint8_t cbw[31];
static uint32_t le(const uint8_t *p){return (uint32_t)p[0]|((uint32_t)p[1]<<8)|((uint32_t)p[2]<<16)|((uint32_t)p[3]<<24);}
static void start(uint8_t op,unsigned len,int dir,unsigned cdb_len){
 memset(cbw,0,sizeof(cbw));memcpy(cbw,"USBC",4);memcpy(cbw+4,"TAG!",4);
 for(unsigned i=0;i<4;i++){cbw[8+i]=(uint8_t)len;len>>=8;}
 cbw[12]=dir?0x80:0;cbw[14]=(uint8_t)cdb_len;cbw[15]=op;
 used=stalls=reads=discarded=batches=0;fail_read=fail_csw=0;d.eject=0;
}
static void run(unsigned status,unsigned residue){
 assert(bot_command(&d,&io,cbw,31)==(status==2?1:0));
 assert(used>=13);
 assert(!memcmp(out+used-13,"USBS",4));assert(!memcmp(out+used-9,"TAG!",4));
 assert(le(out+used-5)==residue);assert(out[used-1]==status);
}
int main(void){
 start(0x12,36,1,6);cbw[19]=36;run(0,0);assert(out[1]&0x80);assert(used==49);assert(!memcmp(out+8,"Forge   ",8));
 start(0x1a,4,1,6);cbw[17]=0x3f;cbw[19]=4;run(0,0);assert(out[2]&0x80);
 start(0x5a,8,1,10);cbw[17]=0x3f;cbw[23]=8;run(0,0);assert(out[3]&0x80);
 start(0x25,8,1,10);run(0,0);assert(out[2]==0x27&&out[3]==0x0f&&out[6]==2&&out[7]==0);
 start(0x9e,32,1,16);cbw[16]=0x10;cbw[28]=32;run(0,0);
 assert(!memcmp(out,"\0\0\0\0\0\0\x27\x0f\0\0\x02\0",12));
 start(0x12,96,1,6);cbw[19]=96;run(0,60);assert(used==109&&!stalls);
 for(unsigned i=36;i<96;i++)assert(out[i]==0);
 start(0x12,255,1,6);cbw[16]=1;cbw[17]=0x83;cbw[19]=255;run(0,220);
 assert(out[1]==0x83&&out[3]==31&&out[4]==2&&out[5]==1&&out[7]==27);
 assert(!memcmp(out+8,"Forge   ",8));assert(!memcmp(out+16,d.serial,19));
 start(0x12,4,1,6);cbw[19]=36;run(2,0);
 start(0x28,1024,1,10);cbw[20]=12;cbw[23]=2;run(0,0);assert(reads==2&&first_lba==12&&out[0]==12&&out[512]==13);
 start(0x28,512,1,10);cbw[19]=0x27;cbw[20]=0x10;cbw[23]=1;run(1,512);assert(!reads&&stalls==1&&d.asc==0x21);
 start(0x28,512,1,10);cbw[23]=1;fail_read=1;run(1,512);assert(reads==1&&stalls==1&&d.asc==0x11);
 start(0x28,9*512,1,10);cbw[23]=9;run(0,0);assert(reads==9&&batches==9&&out[4096]==8);
 io.packet=512;start(0x28,512,1,10);cbw[23]=1;fail_read=1;run(1,512);assert(stalls==1);
 start(0x1b,0,0,6);cbw[19]=3;run(0,0);assert(!d.eject);
 start(0x1b,0,0,6);cbw[19]=2;fail_csw=1;assert(bot_command(&d,&io,cbw,31)==-1&&!d.eject);
 start(0x1b,0,0,6);cbw[19]=2;run(0,0);assert(d.eject);
 start(0x1b,0,0,6);cbw[19]=0;run(0,0);assert(!d.eject);
 /* Every write form is rejected, including a zero-length write, and all
    incoming data is discarded in RAM. No media-write callback exists. */
 const uint8_t writes[]={4,0x0a,0x15,0x2a,0x2e,0x3b,0x41,0x42,0x48,0x55,0x5f,0x89,0x8a,0x8e,0x93,0xaa,0xae};
 for(unsigned i=0;i<sizeof(writes);i++){
  start(writes[i],1024,0,16);run(1,1024);assert(!reads&&discarded==1024&&d.sense==7&&d.asc==0x27);
 }
 start(0x2a,0,0,10);run(1,0);assert(!reads&&d.sense==7);
 start(0x03,18,1,6);cbw[19]=18;run(0,0);assert(out[2]==7&&out[12]==0x27);
 start(0x28,512,0,10);cbw[23]=1;run(2,512);assert(!reads&&discarded==512);
 start(0xff,512,1,16);run(1,512);assert(!reads&&stalls==1);
 start(0,0,0,6);cbw[0]^=1;assert(bot_command(&d,&io,cbw,31)==-2&&!used);
 start(0,0,0,6);assert(bot_command(&d,&io,cbw,30)==-2&&!used);
 start(0x2a,CFT_MAX_TRANSFER+1,0,10);assert(bot_command(&d,&io,cbw,31)==-2&&!reads);
 puts("BOT/SCSI read-only tests passed");
}
