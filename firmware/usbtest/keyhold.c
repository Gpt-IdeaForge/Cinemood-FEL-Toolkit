#include "keyhold.h"
int keyhold_poll(keyhold_t *k,unsigned pending,unsigned raw){
 raw&=0x3fu;
 if((pending&CFT_KEY_UP)||raw==0x3fu){
  k->armed=1;k->samples=0;k->latched=0;
  return 0;
 }
 if(!k->armed||k->latched)return 0;
 if(raw<0x27u||raw>0x2bu){k->samples=0;return 0;}
 if(!(pending&CFT_KEY_DATA))return 0;
 if(++k->samples<CFT_RIGHT_SAMPLES)return 0;
 k->latched=1;
 return 1;
}
