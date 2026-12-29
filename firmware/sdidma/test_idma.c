#include "idma.h"
#include <assert.h>
#include <stdio.h>
int main(void){
 struct sd_desc d[SD_DESC_MAX+1];d[SD_DESC_MAX].flags=0xdeadbeef;
 unsigned n=sd_descriptors(d,SD_A,SD_CHUNK);assert(n==32);assert(d[0].flags==(SD_OWN|SD_DESC_CHAIN|SD_DESC_FIRST|SD_DESC_NOIRQ));
 assert(d[31].flags==(SD_OWN|SD_DESC_CHAIN|SD_DESC_LAST|SD_DESC_END));assert(d[31].next==0);assert(d[SD_DESC_MAX].flags==0xdeadbeef);
 for(unsigned i=0;i<n;i++){assert(d[i].bytes==SD_SEG&&d[i].buf==SD_A+i*SD_SEG);if(i+1<n)assert(d[i].next==SD_DESC+16*(i+1));}
 assert(sd_descriptors(d,SD_B,SD_REF_BYTES)==4);assert(sd_descriptors(d,SD_A+SD_TEST_BYTES-512,512)==1);
 assert(sd_descriptors(d,SD_A+SD_TEST_BYTES-512,1024)==0);assert(sd_descriptors(d,SD_REF,SD_REF_BYTES)==0);assert(sd_descriptors(d,0xfffffe00u,1024)==0);assert(sd_descriptors(d,SD_A+1,512)==0);
 assert(sd_range(0,SD_CHUNK,2047));assert(!sd_range(0,SD_CHUNK,2046));assert(sd_range(0xffffffffu,512,0xffffffffu));assert(!sd_range(0xffffffffu,1024,0xffffffffu));assert(!sd_range(0,1,1));assert(!sd_range(0,0,1));
 assert(sd_phase(0)==-1&&sd_phase(0xff)==3&&sd_phase(0x1c)==3&&sd_phase(0x80)==7&&sd_phase(0x72)==5);
 assert(SD_CLOCK50(4)==0x8140030b);assert(SD_CLOCK50(7)==0x8170030b);
 puts("PASS: IDMA descriptor chain, destination/LBA bounds, phase selection");return 0;
}
