/* SPDX-License-Identifier: GPL-2.0-or-later
 * CINEMOOD IVI A33 experiment, controller initialization only.
 * Based on the register sequence in U-Boot v2025.10:
 * arch/arm/mach-sunxi/dram_sun8i_a33.c and clock_sun6i.c
 * Original DRAM driver copyrights:
 * (C) 2007-2015 Allwinner Technology Co., Jerry Wang
 * (C) 2015 Vishnu Patekar
 * (C) 2014-2015 Hans de Goede
 * Fixed geometry and timing values from the actual board, not auto detection.
 * No PMIC, USB, SD, or external DRAM accesses. Runs entirely in SRAM.
 */
#include <stdint.h>
#define CCU 0x01c20000u
#define COM 0x01c62000u
#define CTL 0x01c63000u
#define RESULT 0x3000u
#define MAGIC 0x44524131u
#define DONE  0x444f4e45u
#ifdef TEST
extern uint32_t hw_read(uint32_t a);
extern void hw_write(uint32_t a,uint32_t v);
static void barrier(void){}
static void delay(void){}
#define POLLS 32u
#else
static inline uint32_t hw_read(uint32_t a){return *(volatile uint32_t*)(uintptr_t)a;}
static inline void hw_write(uint32_t a,uint32_t v){*(volatile uint32_t*)(uintptr_t)a=v;}
static inline void barrier(void){__asm__ volatile("dsb sy":::"memory");}
static void delay(void){
  /* At even 1.2 GHz this is substantially longer than 250 us. */
  unsigned n=1200000u;
  __asm__ volatile("1: subs %0,%0,#1\n bne 1b":"+r"(n)::"cc","memory");
}
#define POLLS 3000000u
#endif
static void wr(uint32_t a,uint32_t v){hw_write(a,v);barrier();}
static void rmw(uint32_t a,uint32_t mask,uint32_t v){wr(a,(hw_read(a)&~mask)|v);}
static int wait_for(uint32_t a,uint32_t mask,uint32_t v){
  for(unsigned i=0;i<POLLS;i++)if((hw_read(a)&mask)==v)return 1;
  wr(RESULT+0x0c,a);wr(RESULT+0x10,hw_read(a));return 0;
}
static void stage(unsigned n){wr(RESULT+8,n);}
static void snapshot(void){
  wr(RESULT+0x14,hw_read(CCU+0x4c));
  wr(RESULT+0x18,hw_read(CCU+0xf4));
  wr(RESULT+0x1c,hw_read(COM));
  wr(RESULT+0x20,hw_read(CTL+0x10));
  wr(RESULT+0x24,hw_read(CTL+0x18));
  wr(RESULT+0x28,hw_read(COM+0x94));
  wr(RESULT+0x2c,hw_read(CTL+0x14c));
  wr(RESULT+0x30,hw_read(CTL+0x348));
  wr(RESULT+0x34,hw_read(CTL+0x3c8));
}
static void complete(unsigned status){wr(RESULT+4,status);wr(RESULT+0x3c,DONE);}
static int baseline(void){
  /* Require the exact idle DDR configuration from both FEL entries.
   * Gate/reset only check MCTL's bit, not unrelated peripherals. */
  return hw_read(CCU+0x20)==3&&hw_read(CCU+0x4c)==0x1800&&
    !(hw_read(CCU+0x60)&0x4000)&&!(hw_read(CCU+0x2c0)&0x4000)&&
    hw_read(CCU+0xf4)==1&&hw_read(CCU+0xf8)==0x30&&
    hw_read(CCU+0xfc)==0x80000000u&&hw_read(CCU+0x15c)==0x81000002u;
}
void dram_test(void){
  for(unsigned i=0;i<0x40;i+=4)wr(RESULT+i,0);
  wr(RESULT,MAGIC);stage(1);
  if(!baseline()){complete(1);return;}
  stage(2); // set known DDR1 PLL, exactly 1104 MHz (DDR clock 552 MHz)
  rmw(CCU+0xf8,0x10000,0x10000);
  wr(CCU+0x2ac,0xf5860000u);
  wr(CCU+0x4c,0xc1002d00u);
  if(!wait_for(CCU+0x4c,0x50000000u,0x10000000u)){complete(2);return;}
  stage(3);
  rmw(CCU+0xf4,0xf,0x80010003u);
  if(!wait_for(CCU+0xf4,0x10000,0)){complete(3);return;}
  rmw(CCU+0x2c0,0x4000,0x4000);
  rmw(CCU+0x60,0x4000,0x4000);
  if((hw_read(CCU+0x2c0)&0x4000)==0||(hw_read(CCU+0x60)&0x4000)==0){
    complete(4);return;
  }
  rmw(CCU+0xfc,0x80000000u,0x80000000u);
  rmw(CCU+0x15c,0x80000000u,0x80000000u);
  stage(4);
  wr(COM+0x98,0);
  wr(CTL+0x1c0,0x0f802f01u);
  wr(CTL+0x0c,0x400f);
  delay();
  /* Exact geometry, MR and timing values read from the running Android.
   * No size autodetection (it writes the actual external memory). */
  wr(COM,0x004318f4u);
  wr(CTL+0x30,0x1c70);wr(CTL+0x34,0x40);wr(CTL+0x38,0x18);wr(CTL+0x3c,0);
  wr(CTL+0x58,0x0b0e180bu);wr(CTL+0x5c,0x0003040fu);
  wr(CTL+0x60,0x0406050au);wr(CTL+0x64,0x0000400cu);
  wr(CTL+0x68,0x05020405u);wr(CTL+0x6c,0x05050403u);
  rmw(CTL+0x78,0xffff,0x3310);
  wr(CTL+0x80,0x02040102u);
  wr(CTL+0x50,276001u|(199u<<20));
  wr(CTL+0x54,110401u|(553u<<20));
  wr(CTL+0x90,0x00430061u);
  rmw(CTL+0x100,0x3f,0); // VTC
  rmw(CTL+0x344,0x600,0x600);rmw(CTL+0x3c4,0x600,0x600); // ODT
  rmw(CTL+0x40,0x40000,0x40000);
  rmw(CTL+0x108,0xc0,0);
  rmw(CTL+0xbc,0x107,0);
  rmw(CTL+0xc0,0x03000000,0x01000000); // single rank from Android CR
  stage(5);
  wr(CTL+0x144,0xbb); // low byte of boot0 ZQ
  wr(CTL,3);delay();
  if(!wait_for(CTL+0x10,1,1)){snapshot();complete(5);return;}
  wr(CTL+0x148,hw_read(CTL+0x14c)|0x10000000u);
  wr(CTL+0x144,0x3b);
  stage(6);
  wr(CTL,0x5f3);delay();
  if(!wait_for(CTL+0x10,1,1)){snapshot();complete(6);return;}
  stage(7);
  /* Strict training check; even if Android showed nonzero training bits,
   * do not assume that a new training error is safe. Report for inspection. */
  if(hw_read(CTL+0x10)&0x0ff00000u){snapshot();complete(7);return;}
  if(!wait_for(CTL+0x18,7,1)){snapshot();complete(8);return;}
  rmw(CTL+0x108,0xc0,0xc0);
  wr(COM+0x94,0x0000ffff);
  rmw(COM+0xc0,0x3ffff,0x3ffff);
  wr(CTL+0x120,0x201);
  delay();snapshot();
  if(hw_read(COM)!=0x004318f4u||hw_read(CTL+0x18)!=1||
     (hw_read(COM+0x94)&1)==0){complete(9);return;}
  stage(8);complete(0); // initialized, not yet memory-tested
}
