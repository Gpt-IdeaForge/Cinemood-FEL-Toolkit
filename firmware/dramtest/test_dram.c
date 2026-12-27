/* SPDX-License-Identifier: GPL-2.0-or-later */
#include <stdint.h>
#include <assert.h>
#include <string.h>
#include <stdio.h>
#define CCU 0x01c20000u
#define COM 0x01c62000u
#define CTL 0x01c63000u
#define RES 0x3000u
static uint32_t ccu[0x300/4],com[0x200/4],ctl[0x400/4],res[0x40/4];
static unsigned mode,writes,pir,phase;
static uint32_t *reg(uint32_t a){
 assert(!(a&3));
 if(a>=CCU&&a<CCU+sizeof ccu)return &ccu[(a-CCU)/4];
 if(a>=COM&&a<COM+sizeof com){assert(ccu[0x60/4]&0x4000);return &com[(a-COM)/4];}
 if(a>=CTL&&a<CTL+sizeof ctl){assert(ccu[0x60/4]&0x4000);return &ctl[(a-CTL)/4];}
 assert(a>=RES&&a<RES+sizeof res);return &res[(a-RES)/4];
}
uint32_t hw_read(uint32_t a){return *reg(a);}
void hw_write(uint32_t a,uint32_t v){
 uint32_t*p=reg(a);*p=v;
 if(a>=CCU)writes++;
 if(a==CCU+0x4c&&mode!=2){*p=(v&~0x40000000u)|0x10000000u;}
 if(a==CCU+0xf4&&mode!=3)*p=v&~0x10000u;
 if(a==CTL){
  pir++;assert((pir==1&&v==3)||(pir==2&&v==0x5f3));
  if(pir==1){ctl[0x10/4]=(mode==5?0:1);ctl[0x14c/4]=0x5bd6f;}
  else {ctl[0x10/4]=(mode==6?0:mode==7?0x9040005f:0x9000005f);ctl[0x18/4]=(mode==8?0:1);}
 }
 if(a==COM+0x94){assert(pir==2&&mode==0);phase=1;}
}
void dram_test(void);
static void run(unsigned m,unsigned result){
 mode=m;writes=pir=phase=0;
 memset(ccu,0,sizeof ccu);memset(com,0,sizeof com);memset(ctl,0,sizeof ctl);memset(res,0,sizeof res);
 ccu[0x20/4]=3;ccu[0x4c/4]=0x1800;ccu[0x60/4]=ccu[0x2c0/4]=0x01000040;
 ccu[0xf4/4]=1;ccu[0xf8/4]=0x30;ccu[0xfc/4]=0x80000000u;ccu[0x15c/4]=0x81000002u;
 if(m==1)ccu[0x4c/4]=0x91002d00u;
 dram_test();
 assert(res[0]==0x44524131&&res[0x3c/4]==0x444f4e45&&res[1]==result);
 if(m==1)assert(!writes);
 if(m==2||m==3)assert(!pir);
 if(!m){assert(phase==1&&pir==2&&res[2]==8&&res[0x1c/4]==0x004318f4u);}
 else assert(!phase);
}
int main(void){run(0,0);run(1,1);run(2,2);run(3,3);run(5,5);run(6,6);run(7,7);run(8,8);puts("DRAM MMIO model tests passed: initialization and bounded failure paths; no external DRAM access");}
