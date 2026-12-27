#include "ramdisk.h"
#include <stddef.h>
/* FAT32, MBR partition starts at LBA 2048. One sector per cluster gives
 * >65525 clusters even on 128 MiB. Two FATs, backup boot and FSInfo. */
enum { START=2048, RESERVED=32, FAT=2017, DATA=START+RESERVED+2*FAT, CLUSTERS=RAM_BLOCKS-DATA, BENCH=65536, FIRST=6 };
static void w16(uint8_t*p,unsigned v){p[0]=v;p[1]=v>>8;}
static void w32(uint8_t*p,uint32_t v){w16(p,v);w16(p+2,v>>16);}
static void bytes(uint8_t*p,const void*q,unsigned n){const uint8_t*s=q;while(n--)*p++=*s++;}
static uint8_t *cluster(uint8_t*d,unsigned c){return d+512u*(DATA+c-2);}
static void entry(uint8_t*p,const char*n,unsigned attr,unsigned c,unsigned size){
 bytes(p,n,11);p[11]=attr;w16(p+16,0x5c21);w16(p+18,0x5c21);w16(p+24,0x5c21);
 w16(p+20,c>>16);w16(p+26,c);w32(p+28,size);
}
int ramdisk_init(uint8_t*d,unsigned fill){
 /* Aligned 32-bit native stores, not FEL transfers. */
 uint32_t *p=(uint32_t*)d;
 for(unsigned i=0;i<RAM_BYTES/4;i++)p[i]=0;
 if(!fill)return 1;
 uint8_t *m=d+446; m[1]=0xfe;m[2]=0xff;m[3]=0xff;m[4]=0x0c;m[5]=0xfe;m[6]=0xff;m[7]=0xff;
 w32(m+8,START);w32(m+12,RAM_BLOCKS-START);w16(d+510,0xaa55);
 uint8_t*b=d+512u*START;
 b[0]=0xeb;b[1]=0x58;b[2]=0x90;bytes(b+3,"MSDOS5.0",8);w16(b+11,512);b[13]=1;w16(b+14,RESERVED);b[16]=2;
 b[21]=0xf8;w16(b+24,63);w16(b+26,255);w32(b+28,START);w32(b+32,RAM_BLOCKS-START);w32(b+36,FAT);
 w32(b+44,2);w16(b+48,1);w16(b+50,6);b[64]=0x80;b[66]=0x29;w32(b+67,0x43465450);
 bytes(b+71,"IDEAFORGE  ",11);bytes(b+82,"FAT32   ",8);w16(b+510,0xaa55);bytes(b+6*512,b,512);
 uint8_t*fs=b+512;w32(fs,0x41615252);w32(fs+484,0x61417272);w32(fs+488,CLUSTERS-(FIRST-2+BENCH));w32(fs+492,FIRST+BENCH);w32(fs+508,0xaa550000);bytes(b+7*512,fs,512);
 uint8_t*f=b+RESERVED*512;w32(f,0x0ffffff8);w32(f+4,0xffffffff);
 for(unsigned c=2;c<FIRST;c++)w32(f+c*4,0x0fffffff);
 for(unsigned c=FIRST;c<FIRST+BENCH;c++)w32(f+c*4,c==FIRST+BENCH-1?0x0fffffff:c+1);
 bytes(f+FAT*512,f,FAT*512);
 static const char readme[]="IdeaForge USB Disk\r\nCinemood FEL Toolkit 0.5.0\r\nVolatile RAM disk, read-only. Data is lost when leaving Mass Storage.\r\n";
 static const char info[]="Benchmark.bin: 32 MiB deterministic data for read-speed testing.\r\n";
 uint8_t*r=cluster(d,2);entry(r,"IDEAFORGE  ",8,0,0);entry(r+32,"README  TXT",0x20,3,sizeof(readme)-1);entry(r+64,"DOCS       ",0x10,4,0);
 entry(r+96,"BENCHMARBIN",0x20,FIRST,BENCH*512u);
 /* VFAT long filename Benchmark.bin, one LFN entry, precedes its short entry. */
 uint8_t*lf=r+96;bytes(r+128,lf,32);for(unsigned i=0;i<32;i++)lf[i]=0xff;
 lf[0]=0x41;lf[11]=0x0f;lf[12]=0;lf[26]=lf[27]=0;
 unsigned sum=0;for(unsigned i=0;i<11;i++)sum=((sum>>1)|((sum&1)<<7))+r[128+i],sum&=255;lf[13]=sum;
 static const char longname[]="Benchmark.bin";static const uint8_t pos[]={1,3,5,7,9,14,16,18,20,22,24,28,30};
 for(unsigned i=0;i<13;i++)w16(lf+pos[i],(uint8_t)longname[i]);
 bytes(cluster(d,3),readme,sizeof(readme)-1);
 uint8_t*dir=cluster(d,4);entry(dir,".          ",0x10,4,0);entry(dir+32,"..         ",0x10,0,0);entry(dir+64,"INFO    TXT",0x20,5,sizeof(info)-1);
 bytes(cluster(d,5),info,sizeof(info)-1);
 p=(uint32_t*)cluster(d,FIRST);
 for(unsigned i=0;i<BENCH*128u;i++)p[i]=i^(i<<13)^0x4973769bu;
 return 1;
}
