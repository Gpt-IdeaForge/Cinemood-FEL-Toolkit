/* GPL-2.0-or-later; derived from verified V3 cache experiment. */
#include "cache.h"
#include "ramdisk.h"
#define M(a) (*(volatile uint32_t *)(uintptr_t)(a))
#define L1 0x47ffc000u
#define L2 0x47ffb000u
#define GET(fn,reg) static inline uint32_t fn(void){uint32_t x;__asm__ volatile("mrc p15,0,%0," reg:"=r"(x));return x;}
#define SET(fn,reg) static inline void fn(uint32_t x){__asm__ volatile("mcr p15,0,%0," reg "\n isb"::"r"(x):"memory");}
GET(sctlr,"c1,c0,0") GET(actlr,"c1,c0,1") GET(ttbr,"c2,c0,0") GET(ttbcr,"c2,c0,2") GET(dacr,"c3,c0,0") GET(midr,"c0,c0,0") GET(mpidr,"c0,c0,5")
SET(ws,"c1,c0,0") SET(wa,"c1,c0,1") SET(wt,"c2,c0,0") SET(wb,"c2,c0,2") SET(wd,"c3,c0,0")
static inline void dsb(void){__asm__ volatile("dsb sy":::"memory");}
static inline uint32_t cpsr(void){uint32_t x;__asm__ volatile("mrs %0,cpsr":"=r"(x));return x;}
static inline void sync(void){uint32_t z=0;dsb();__asm__ volatile("mcr p15,0,%0,c7,c5,0\n mcr p15,0,%0,c8,c7,0\n dsb sy\n isb"::"r"(z):"memory");}
uint32_t timer32(void){uint32_t l,h;__asm__ volatile("isb\n mrrc p15,0,%0,%1,c14":"=r"(l),"=r"(h)::"memory");return l;}
static uint32_t clidr(void){uint32_t x;__asm__ volatile("mrc p15,1,%0,c0,c0,1":"=r"(x));return x;}
static uint32_t csselr(void){uint32_t x;__asm__ volatile("mrc p15,2,%0,c0,c0,0":"=r"(x));return x;}
static void sel(uint32_t x){__asm__ volatile("mcr p15,2,%0,c0,c0,0\n isb"::"r"(x):"memory");}
static uint32_t geometry(uint32_t x){sel(x);uint32_t g;__asm__ volatile("mrc p15,1,%0,c0,c0,0":"=r"(g));return g;}
static void cache(int clean){uint32_t cl=clidr(),old=csselr();dsb();for(unsigned l=0;l<7;l++){unsigned t=(cl>>(3*l))&7;if(t<2||t>4)continue;uint32_t g=geometry(l<<1);unsigned ways=((g>>3)&1023)+1,sets=((g>>13)&32767)+1,shift=(g&7)+4;unsigned wshift=ways>1?__builtin_clz(ways-1):0;for(unsigned w=0;w<ways;w++)for(unsigned s=0;s<sets;s++){uint32_t a=(l<<1)|(s<<shift)|(w<<wshift);if(clean)__asm__ volatile("mcr p15,0,%0,c7,c14,2"::"r"(a):"memory");else __asm__ volatile("mcr p15,0,%0,c7,c6,2"::"r"(a):"memory");}}dsb();sel(old);}

/* terminal mode: no returning to FEL except reset. SRAM code/data is normal
 * WBWA, stack/config NC, RAM disk WBWA XN, device registers strongly ordered. */
static uint32_t desc(unsigned i,uint32_t end){uint32_t p=i<<20;
 if(!i)return L2|1u;
 if(i>=0x10&&i<=0x1f)return p|0x412u;
 if(i==0x47f)return p|0x1412u;
 if(i>=0x480&&i<end)return p|0x141eu;
 if(i==0xfff)return p|0x1402u;
 return 0;
}
static uint32_t page(unsigned i){return (i<<12)|((i>=2&&i<=4)?0x5eu:0x53u);}
int cache_enable(uint32_t blocks){
 if(!ramdisk_size_ok(blocks))return 0;
 uint32_t end=(RAM_BASE>>20)+(blocks>>11);
 uint32_t s=sctlr(),a=actlr();
 if(s!=0x00c52878||ttbcr()||((midr()>>4)&0xfff)!=0xc07||(mpidr()&0xffffff)||(cpsr()&0xe0)!=0xc0)return 0;
 dsb();wa(a|0x40);if(actlr()!=(a|0x40))return 0;
 for(unsigned i=0;i<256;i++)M(L2+4*i)=page(i);
 for(unsigned i=0;i<4096;i++)M(L1+4*i)=desc(i,end);
 dsb();
 for(unsigned i=0;i<256;i++)if(M(L2+4*i)!=page(i))return 0;
 for(unsigned i=0;i<4096;i++)if(M(L1+4*i)!=desc(i,end))return 0;
 sync();wb(0);wt(L1);wd(1);sync();if(ttbr()!=L1||ttbcr()||dacr()!=1)return 0;
 cache(0);ws(s|0x1005);return sctlr()==(s|0x1005);
}

/* Immutable medium: publish all dirty cache lines to DRAM once, before
 * arming the noncoherent USB DMA engine. No later CPU stores target disk. */
void cache_publish_ramdisk(void){cache(1);dsb();}

/* After RAM initialization, RW media is identity-mapped Normal NC, XN.
 * Clean/invalidate before changing attributes; break-before-make, then
 * invalidate TLB again. No access to disk between the two transitions.
 * SRAM and MMIO mappings are untouched, so the verified IN path is unchanged. */
int cache_ramdisk_nc(uint32_t blocks){
 if(!ramdisk_size_ok(blocks))return 0;
 uint32_t begin=RAM_BASE>>20,end=begin+(blocks>>11);
 for(unsigned i=begin;i<end;i++)if(M(L1+4*i)!=desc(i,end))return 0;
 cache(1);dsb();
 for(unsigned i=begin;i<end;i++)M(L1+4*i)=0;
 sync();
 for(unsigned i=begin;i<end;i++)M(L1+4*i)=(i<<20)|0x1412u;
 sync();
 for(unsigned i=begin;i<end;i++)if(M(L1+4*i)!=((i<<20)|0x1412u))return 0;
 return 1;
}
/* Bulk benchmark receive buffer only: aligned complete cache lines.
 * Clean+invalidate before RX; invalidate (never clean) after RX stops. */
void cache_rx_range(uint32_t address,uint32_t length,int prepare){
 uint32_t c;__asm__ volatile("mrc p15,0,%0,c0,c0,1":"=r"(c));
 uint32_t line=4u<<((c>>16)&15u);
 dsb();
 for(uint32_t a=address;a<address+length;a+=line){
  if(prepare)__asm__ volatile("mcr p15,0,%0,c7,c14,1"::"r"(a):"memory");
  else __asm__ volatile("mcr p15,0,%0,c7,c6,1"::"r"(a):"memory");
 }
 dsb();
}
