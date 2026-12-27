#include "ramdisk.h"
#include <stddef.h>
/* FAT32 with one sector per cluster for all allowed sizes. */
enum { START=2048, RESERVED=32, BENCH=65536, FIRST=6 };
static void w16(uint8_t*p,unsigned v){p[0]=v;p[1]=v>>8;}
static void w32(uint8_t*p,uint32_t v){w16(p,v);w16(p+2,v>>16);}
static void bytes(uint8_t*p,const void*q,unsigned n){const uint8_t*s=q;while(n--)*p++=*s++;}
static uint8_t *cluster(uint8_t*d,unsigned data,unsigned c){return d+512u*(data+c-2);}
static void entry(uint8_t*p,const char*n,unsigned attr,unsigned c,unsigned size){
 bytes(p,n,11);p[11]=attr;w16(p+16,0x5c21);w16(p+18,0x5c21);w16(p+24,0x5c21);
 w16(p+20,c>>16);w16(p+26,c);w32(p+28,size);
}
static void file(uint8_t*p,const char*shortname,const char*longname,unsigned c,unsigned size){
 entry(p+32,shortname,0x20,c,size);
 for(unsigned i=0;i<32;i++)p[i]=0xff;
 p[0]=0x41;p[11]=0x0f;p[12]=0;p[26]=p[27]=0;
 unsigned sum=0;for(unsigned i=0;i<11;i++){sum=((sum>>1)|((sum&1)<<7))+(unsigned char)shortname[i];sum&=255;}p[13]=sum;
 static const uint8_t pos[]={1,3,5,7,9,14,16,18,20,22,24,28,30};
 unsigned end=0;
 for(unsigned i=0;i<13;i++){unsigned ch=end?0xffff:(unsigned char)longname[i];w16(p+pos[i],ch);if(!ch)end=1;}
}
static void chain(uint8_t*f,unsigned start,unsigned n){
 for(unsigned c=start;c<start+n;c++)w32(f+c*4,c==start+n-1?0x0fffffff:c+1);
}
/* Noncryptographic 32-bit PRNG with nonzero host-supplied seed. Both files
 * receive separate, non-overlapping stretches of the stream. */
static uint32_t random_words(uint32_t*p,unsigned n,uint32_t x){
 for(unsigned i=0;i<n;i++){x^=x<<13;x^=x>>17;x^=x<<5;p[i]=x;}
 return x;
}
int ramdisk_init(uint8_t*d,uint32_t blocks,unsigned fill,uint32_t seed){
 if(!ramdisk_size_ok(blocks)||fill>1||!seed||((uintptr_t)d&3))return 0;
 unsigned part=blocks-START, fat=(part-RESERVED+2+129)/130;
 unsigned data=START+RESERVED+2*fat, clusters=blocks-data;
 unsigned big=blocks/2, used=FIRST-2+BENCH+big;
 if(clusters<65525||fat*128<clusters+2||used>=clusters)return 0;
 uint32_t *p=(uint32_t*)d;
 for(unsigned i=0;i<blocks*128u;i++)p[i]=0;
 if(!fill)return 1;
 uint8_t *m=d+446; m[1]=0xfe;m[2]=0xff;m[3]=0xff;m[4]=0x0c;m[5]=0xfe;m[6]=0xff;m[7]=0xff;
 w32(m+8,START);w32(m+12,part);w16(d+510,0xaa55);
 uint8_t*b=d+512u*START;
 b[0]=0xeb;b[1]=0x58;b[2]=0x90;bytes(b+3,"MSDOS5.0",8);w16(b+11,512);b[13]=1;w16(b+14,RESERVED);b[16]=2;
 b[21]=0xf8;w16(b+24,63);w16(b+26,255);w32(b+28,START);w32(b+32,part);w32(b+36,fat);
 w32(b+44,2);w16(b+48,1);w16(b+50,6);b[64]=0x80;b[66]=0x29;w32(b+67,seed);
 bytes(b+71,"IdeaForge  ",11);bytes(b+82,"FAT32   ",8);w16(b+510,0xaa55);bytes(b+6*512,b,512);
 uint8_t*fs=b+512;w32(fs,0x41615252);w32(fs+484,0x61417272);w32(fs+488,clusters-used);w32(fs+492,FIRST+BENCH+big);w32(fs+508,0xaa550000);bytes(b+7*512,fs,512);
 uint8_t*f=b+RESERVED*512;w32(f,0x0ffffff8);w32(f+4,0xffffffff);
 for(unsigned c=2;c<FIRST;c++)w32(f+c*4,0x0fffffff);
 chain(f,FIRST,BENCH);chain(f,FIRST+BENCH,big);bytes(f+fat*512,f,fat*512);
 static const char readme[]="IdeaForge USB Disk\r\nCinemood FEL Toolkit 0.5.1\r\nVolatile RAM disk, read-only. Data is lost when leaving Mass Storage.\r\n";
 static const char info[]="benchmark.bin: 32 MiB. largefile.bin: half the disk size. Pseudorandom test data.\r\n";
 uint8_t*r=cluster(d,data,2);entry(r,"IdeaForge  ",8,0,0);entry(r+32,"README  TXT",0x20,3,sizeof(readme)-1);entry(r+64,"DOCS       ",0x10,4,0);
 file(r+96,"BENCHM~1BIN","benchmark.bin",FIRST,BENCH*512u);
 file(r+160,"LARGEF~1BIN","largefile.bin",FIRST+BENCH,big*512u);
 bytes(cluster(d,data,3),readme,sizeof(readme)-1);
 uint8_t*dir=cluster(d,data,4);entry(dir,".          ",0x10,4,0);entry(dir+32,"..         ",0x10,0,0);entry(dir+64,"INFO    TXT",0x20,5,sizeof(info)-1);
 bytes(cluster(d,data,5),info,sizeof(info)-1);
 seed=random_words((uint32_t*)cluster(d,data,FIRST),BENCH*128u,seed);
 random_words((uint32_t*)cluster(d,data,FIRST+BENCH),big*128u,seed);
 return 1;
}
