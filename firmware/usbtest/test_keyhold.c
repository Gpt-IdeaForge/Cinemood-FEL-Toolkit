#include "keyhold.h"
#include <assert.h>
#include <stdio.h>
static void samples(keyhold_t *k,unsigned raw,unsigned count){
 for(unsigned i=0;i<count;i++)assert(!keyhold_poll(k,CFT_KEY_DATA,raw));
}
int main(void){
 keyhold_t k={0};
 samples(&k,0x29,CFT_RIGHT_SAMPLES*2); // held before idle: no action
 assert(!keyhold_poll(&k,0,0x3f));
 const unsigned other[]={0x08,0x14,0x1f,0x34};
 for(unsigned i=0;i<sizeof(other)/sizeof(other[0]);i++)samples(&k,other[i],CFT_RIGHT_SAMPLES*2);
 samples(&k,0x29,400);
 for(unsigned i=0;i<100000;i++)assert(!keyhold_poll(&k,0,0x29)); // stale ADC never counts
 assert(!keyhold_poll(&k,CFT_KEY_UP,0x29)); // key-up wins over stale data
 samples(&k,0x29,400);
 assert(!keyhold_poll(&k,CFT_KEY_DATA,0x1f)); // another key cancels hold
 samples(&k,0x29,CFT_RIGHT_SAMPLES-1);
 assert(keyhold_poll(&k,CFT_KEY_DATA,0x28));
 samples(&k,0x29,CFT_RIGHT_SAMPLES*2); // exactly one trigger per hold
 assert(!keyhold_poll(&k,0,0x3f));
 samples(&k,0x2b,CFT_RIGHT_SAMPLES-1);
 assert(keyhold_poll(&k,CFT_KEY_DATA,0x27)); // measured value ±2
 puts("LRADC hold tests passed");
}
