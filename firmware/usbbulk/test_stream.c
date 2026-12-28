#include "stream.h"
#include "osdesc.h"
#include <assert.h>
#include <stdio.h>
int main(void){
 assert(CFT_BUFFER==128*1024&&CFT_WORDS==32768);
 assert(stream_word(0)!=stream_word(1));
 for(unsigned mode=0;mode<3;mode++)for(unsigned m=1;m<=128;m++)
  assert(stream_mode_ok(mode,m,512));
 assert(!stream_mode_ok(1,1,64)&&!stream_mode_ok(0,0,512)&&!stream_mode_ok(3,1,512)&&!stream_mode_ok(0,129,512));
 assert(sizeof(ms_compat)==40&&sizeof(ms_string)==18&&sizeof(ms_props)==ms_props[0]+256u*ms_props[1]);
 printf("pattern %08x %08x %08x\n",stream_word(0),stream_word(1),stream_word(32767));
 return 0;
}
