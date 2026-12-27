/* GPL-2.0-or-later; Cinemood A33 FEL DRAM experiment V3. */
#include <stdint.h>
#define M(a) (*(volatile uint32_t *)(uintptr_t)(a))
#define Q(n) M(0x4000+4*(n))
#define R(n) M(0x4040+4*(n))
#define L1 0x47ffc000u
#define L2 0x47ffb000u
#define SRC 0x48000000u
#define DST 0x50000000u
#define LEAF __attribute__((noinline))
static uint32_t pattern(uint32_t x,uint32_t seed){return x^(x<<13)^seed;}
static LEAF void write_words(volatile uint32_t *p,uint32_t n,uint32_t first,uint32_t seed){for(uint32_t i=0;i<n;i++)p[i]=pattern(first+i,seed);}
static LEAF void copy_words(volatile uint32_t *d,volatile uint32_t *s,uint32_t n){for(uint32_t i=0;i<n;i++)d[i]=s[i];}
static LEAF uint32_t verify_words(volatile uint32_t *p,uint32_t n,uint32_t first,uint32_t seed){for(uint32_t i=0;i<n;i++)if(p[i]!=pattern(first+i,seed))return i;return n;}
static LEAF uint32_t raw_words(volatile uint32_t *p,uint32_t n){uint32_t a=0;for(uint32_t i=0;i<n;i++)a^=p[i];return a;}
/* 1 MiB sections, except low SRAM using 4 KiB pages. TRE=AFE=0. */
static uint32_t desc(unsigned i,unsigned mode){uint32_t p=i<<20;
    if(!i)return L2|1u; /* coarse table, domain 0 */
    if(i>=0x10&&i<=0x1f)return p|0x412u; /* strongly ordered, XN */
    if(i==0x47f)return p|0x1412u; /* table storage NC, XN */
    if(i>=0x480&&i<0x580)return p|(mode==3?0x141eu:0x1412u); /* WBWA vs NC, XN */
    if(i==0xfff)return p|0x1402u; /* ROM, NC, executable */
    return 0;
}
static uint32_t page(unsigned i){uint32_t p=i<<12;
    if(i==2||i==3)return p|0x25eu; /* priv RO, normal WBWA, executable */
    return p|0x53u; /* priv RW, normal NC, XN */
}
#ifdef HOST_TEST
#include <assert.h>
#include <stdio.h>
int main(void){
    uint32_t a[2048], b[2048];
    write_words(a,2048,0,0x1234); write_words(b,2048,0,0x5678);
    assert(verify_words(a,2048,0,0x1234)==2048);
    assert(verify_words(b,2048,0,0x1234)==0);
    copy_words(b,a,2048); assert(verify_words(b,2048,0,0x1234)==2048);
    b[1024]^=1; assert(verify_words(b,2048,0,0x1234)==1024);
    assert(raw_words(a,2048)==0);
    assert(desc(0,2)==0x47ffb001 && desc(0,3)==desc(0,2));
    assert(page(2)==0x225e && page(3)==0x325e && page(4)==0x4053 && page(5)==0x5053);
    assert(desc(0x47f,3)==0x47f01412 && desc(0x480,2)==0x48001412 && desc(0x480,3)==0x4800141e);
    assert(desc(0x57f,3)==0x57f0141e && desc(0x580,3)==0);
    puts("PASS: pattern, poison, corruption detection and descriptor mappings"); return 0;
}
#else
#define GET(fn,reg) static inline uint32_t fn(void){uint32_t x;__asm__ volatile("mrc p15,0,%0," reg:"=r"(x));return x;}
#define SET(fn,reg) static inline void fn(uint32_t x){__asm__ volatile("mcr p15,0,%0," reg "\n isb"::"r"(x):"memory");}
GET(sctlr,"c1,c0,0") GET(actlr,"c1,c0,1") GET(ttbr,"c2,c0,0") GET(ttbcr,"c2,c0,2") GET(dacr,"c3,c0,0") GET(freq,"c14,c0,0") GET(midr,"c0,c0,0") GET(mpidr,"c0,c0,5") GET(ctr,"c0,c0,1")
SET(ws,"c1,c0,0") SET(wa,"c1,c0,1") SET(wt,"c2,c0,0") SET(wb,"c2,c0,2") SET(wd,"c3,c0,0")
static inline void dsb(void){__asm__ volatile("dsb sy":::"memory");}
static inline uint32_t cpsr(void){uint32_t x;__asm__ volatile("mrs %0,cpsr":"=r"(x));return x;}
static inline void sync(void){uint32_t z=0;dsb();__asm__ volatile("mcr p15,0,%0,c7,c5,0\n mcr p15,0,%0,c8,c7,0\n dsb sy\n isb"::"r"(z):"memory");}
static uint64_t ticks(void){uint32_t l,h;__asm__ volatile("isb\n mrrc p15,0,%0,%1,c14":"=r"(l),"=r"(h)::"memory");return ((uint64_t)h<<32)|l;}
static uint32_t clidr(void){uint32_t x;__asm__ volatile("mrc p15,1,%0,c0,c0,1":"=r"(x));return x;}
static uint32_t csselr(void){uint32_t x;__asm__ volatile("mrc p15,2,%0,c0,c0,0":"=r"(x));return x;}
static void sel(uint32_t x){__asm__ volatile("mcr p15,2,%0,c0,c0,0\n isb"::"r"(x):"memory");}
static uint32_t geometry(uint32_t x){sel(x);uint32_t g;__asm__ volatile("mrc p15,1,%0,c0,c0,0":"=r"(g));return g;}
static void cache(int clean){uint32_t cl=clidr(),old=csselr();dsb();for(unsigned l=0;l<7;l++){unsigned t=(cl>>(3*l))&7;if(t<2||t>4)continue;uint32_t g=geometry(l<<1);unsigned ways=((g>>3)&1023)+1,sets=((g>>13)&32767)+1,shift=(g&7)+4;unsigned wshift=ways>1?__builtin_clz(ways-1):0;for(unsigned w=0;w<ways;w++)for(unsigned s=0;s<sets;s++){uint32_t a=(l<<1)|(s<<shift)|(w<<wshift);if(clean)__asm__ volatile("mcr p15,0,%0,c7,c14,2"::"r"(a):"memory");else __asm__ volatile("mcr p15,0,%0,c7,c6,2"::"r"(a):"memory");}}dsb();sel(old);}
static int ready(void){return M(0x01c20000)==0x90001300&&M(0x01c20028)==0x90041811&&M(0x01c20050)==0x20003&&M(0x01c20054)==0x2110&&M(0x01c2015c)==0x81000002&&M(0x01c2004c)==0x91002d00&&M(0x01c200f4)==0x80000003&&(M(0x01c20060)&0x4000)&&(M(0x01c202c0)&0x4000)&&M(0x01c62000)==0x4318f4&&M(0x01c63018)==1&&(M(0x01c63010)&0x0ff00001)==1&&(M(0x01c62094)&1);}
void bench_entry(uint32_t c,uint32_t sp){
    uint32_t s=sctlr(),t=ttbr(),b=ttbcr(),d=dacr(),a=actlr(),op=Q(2),off=Q(3),len=Q(4),seed=Q(5),mode=Q(6),status=1;
    uint64_t elapsed=0;int changed=0,dc=0;
    for(unsigned i=0;i<48;i++)R(i)=0;
    R(0)=0x42454e34;for(unsigned i=1;i<=5;i++)R(i+2)=Q(i);
    R(15)=mode;R(10)=freq();R(11)=R(16)=R(17)=s;R(18)=c;R(19)=sp;
    R(20)=R(23)=R(26)=t;R(21)=R(24)=R(27)=b;R(22)=R(25)=R(28)=d;
    R(33)=R(34)=a;R(35)=midr();R(36)=mpidr();R(37)=clidr();R(38)=ctr();R(39)=cpsr();
    if(Q(0)!=0x42525134||!Q(1)||mode>3||op>8||((op==0||op==8)?(off||len):(!len||len>0x800000||off>=0x8000000||len>0x8000000-off||((off|len)&3)))||(op==7&&len!=8192)||(op==8&&mode))goto out;
    status=2;if(!ready())goto out;status=3;if(s!=0x00c52878||b)goto out;
    status=8;if(((c&31)!=19&&(c&31)!=31)||(c&32)||sp<0x5200||sp>=0x8000||(cpsr()&0xe0)!=0xc0||((R(35)>>4)&0xfff)!=0xc07||(R(36)&0xffffff))goto out;
    {uint32_t old=csselr(),cl=R(37);if((cl&7)>=2)R(40)=geometry(0);if((cl&7)==1||(cl&7)==3)R(41)=geometry(1);if(((cl>>3)&7)>=2)R(42)=geometry(2);sel(old);}
    if(op==8){ /* Explicit, one-way for this boot session; never clear SMP here. */
        status=12;dsb();wa(a|0x40);R(34)=actlr();if(R(34)!=(a|0x40))goto out;status=0;elapsed=ticks();goto out;
    }
    if(mode && !(a&0x40)){status=12;goto out;}
    if(mode>=2){status=9;for(unsigned i=0;i<256;i++)M(L2+4*i)=page(i);for(unsigned i=0;i<4096;i++)M(L1+4*i)=desc(i,mode);dsb();
        for(unsigned i=0;i<256;i++)if(M(L2+4*i)!=page(i))goto out;
        for(unsigned i=0;i<4096;i++)if(M(L1+4*i)!=desc(i,mode))goto out;
        R(30)=1;sync();changed=1;wb(0);wt(L1);wd(1);sync();R(23)=ttbr();R(24)=ttbcr();R(25)=dacr();status=10;
        if(R(23)!=L1||R(24)||R(25)!=1)goto restore;
        if(mode==3)cache(0);ws(s|0x1001|(mode==3?4:0));dc=mode==3;R(16)=sctlr();if(R(16)!=(s|0x1001|(dc?4:0)))goto restore;
        status=11;R(31)=M(L1);R(43)=M(L2+8);R(44)=M(L2+16);R(45)=M(L1+4*0x480);
        if(R(31)!=desc(0,mode)||R(43)!=page(2)||R(44)!=page(4)||R(45)!=desc(0x480,mode)||!ready())goto restore;R(30)=2;
    }else if(mode==1){sync();changed=1;ws(s|0x1000);R(16)=sctlr();status=6;if(R(16)!=(s|0x1000))goto restore;}
    status=0;
    if(!op)elapsed=ticks();else{
        volatile uint32_t *src=(void*)(uintptr_t)(SRC+off),*dst=(void*)(uintptr_t)(DST+off);uint32_t n=len/4,first=off/4,bad=n,checksum=0;volatile uint32_t *p=op==4?dst:src;
        dsb();uint64_t start=ticks();
        if(op==1)write_words(src,n,first,seed);else if(op==6)write_words(dst,n,first,seed);else if(op==3)copy_words(dst,src,n);else if(op==5||op==7)checksum=raw_words(src,n);else bad=verify_words(p,n,first,seed);
        dsb();elapsed=ticks()-start;
        if(op==7){uint64_t hot=ticks();for(unsigned j=0;j<64;j++)checksum+=raw_words(src,n);dsb();uint64_t h=ticks()-hot;R(46)=(uint32_t)h;R(47)=h>>32;}
        if(op==5||op==7)R(14)=checksum;
        if(bad!=n){R(12)=off+4*bad;R(13)=pattern(first+bad,seed);R(14)=p[bad];status=4;}
    }
restore:
    if(changed){if(dc){uint64_t begin=ticks();cache(1);dsb();R(32)=(uint32_t)(ticks()-begin);}ws(s);if(sctlr()!=s){R(2)=7;dsb();for(;;)__asm__ volatile("nop");}sync();if(mode>=2){wt(t);wb(b);wd(d);sync();}}
    if(!ready()&&!status)status=5;
out:
    R(17)=sctlr();R(26)=ttbr();R(27)=ttbcr();R(28)=dacr();R(34)=actlr();
    if(R(17)!=s||R(26)!=t||R(27)!=b||R(28)!=d||(op!=8&&R(34)!=a))status=7;
    R(2)=status;R(8)=(uint32_t)elapsed;R(9)=elapsed>>32;dsb();
}
#endif
