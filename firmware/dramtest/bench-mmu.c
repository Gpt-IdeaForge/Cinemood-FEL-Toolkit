/* SPDX-License-Identifier: GPL-2.0-or-later
 * CINEMOOD IVI A33: I-cache vs MMU + I-cache benchmark, executed from SRAM.
 * Temporary ARMv7 short-descriptor identity map, no D-cache.
 * Restores SCTLR/TTBR0/TTBCR/DACR before returning to FEL.
 * No controller, clock, PMIC, USB or storage writes.
 */
#include <stdint.h>
#include <stddef.h>

#define AREA 0x08000000u
#define BLOCK 0x00800000u
#define SRC 0x48000000u
#define DST 0x50000000u
#define REQ_MAGIC 0x42525133u
#define RES_MAGIC 0x42454e33u
#define DONE 0x444f4e45u
enum { PROBE, FILL, VERIFY, COPY, VERIFY_COPY };
enum { OK, BAD_REQUEST, NOT_READY, CACHED, MISMATCH, CLOCK_CHANGED, ICACHE_FAILED, RESTORE_FAILED, CPU_STATE, TABLE_FAILED, MMU_FAILED, MMU_PROBE_FAILED };
enum { BASELINE, ICACHE, MMU_ICACHE };
#define TABLE 0x47ffc000u
#define SECTION 0x402u /* section, domain 0, privileged RW, user no access */
#define XN 0x10u
#define NORMAL_NC 0x1000u
#define NORMAL_WBWA 0x100cu
_Static_assert((TABLE & 0x3fffu)==0, "TTBR0 alignment");
/* Identity map for SRAM, A33 peripheral aperture, scratch table and test
 * ranges. Other addresses fault. High vector ROM is executable. */
static uint32_t descriptor(uint32_t i) {
    uint32_t pa=i<<20;
    if(i==0) return pa|SECTION|NORMAL_WBWA;
    if(i>=0x10u && i<=0x1fu) return pa|SECTION|XN;
    if(i>=0x47fu && i<0x580u) return pa|SECTION|XN|NORMAL_NC;
    if(i==0xfffu) return pa|SECTION|NORMAL_NC;
    return 0;
}

struct request { uint32_t magic, seq, op, offset, length, seed, mode; };
struct result {
    uint32_t magic, done, status, seq, op, offset, length, seed;
    uint32_t ticks_lo, ticks_hi, freq, sctlr, fail_offset, expected, actual, mode;
    uint32_t active_sctlr, restored_sctlr;
    uint32_t cpsr, sp, ttbr0, ttbcr, dacr;
    uint32_t active_ttbr0, active_ttbcr, active_dacr;
    uint32_t restored_ttbr0, restored_ttbcr, restored_dacr, restored_cpsr;
    uint32_t table_check, probe_value;
};
_Static_assert(sizeof(struct request)==28, "request ABI");
_Static_assert(sizeof(struct result)==128, "result ABI");

static int valid(const struct request *q) {
    if(q->magic!=REQ_MAGIC || !q->seq || q->op>VERIFY_COPY || q->mode>MMU_ICACHE) return 0;
    if(q->op==PROBE) return q->offset==0 && q->length==0;
    return q->length && q->length<=BLOCK && q->offset<AREA &&
           q->length<=AREA-q->offset && !((q->offset|q->length)&3u);
}
static uint32_t word(uint32_t index, uint32_t seed) {
    /* Address-dependent, invertible over uint32_t; complementary seeds. */
    return index ^ (index<<13) ^ seed;
}
static uint32_t transfer(const struct request *q, volatile uint32_t *src,
                         volatile uint32_t *dst, volatile struct result *r) {
    uint32_t first=q->offset/4, count=q->length/4;
    if(q->op==FILL) {
        for(uint32_t i=0;i<count;i++) src[i]=word(first+i,q->seed);
    } else if(q->op==COPY) {
        for(uint32_t i=0;i<count;i++) dst[i]=src[i];
    } else {
        volatile uint32_t *p=q->op==VERIFY_COPY?dst:src;
        for(uint32_t i=0;i<count;i++) {
            uint32_t expected=word(first+i,q->seed), actual=p[i];
            if(actual!=expected) {
                r->fail_offset=q->offset+i*4;
                r->expected=expected;
                r->actual=actual;
                return MISMATCH;
            }
        }
    }
    return OK;
}
#ifdef HOST_TEST
#include <assert.h>
#include <stdio.h>
int main(void) {
    uint32_t src[1024]={0},dst[1024]={0};
    struct result r={0};
    struct request q={REQ_MAGIC,17,FILL,AREA-4096,4096,0x55aa55aa,BASELINE};
    assert(valid(&q));
    assert(transfer(&q,src,dst,&r)==OK);
    q.op=VERIFY; assert(transfer(&q,src,dst,&r)==OK);
    uint32_t old=src[17]; src[17]^=1;
    assert(transfer(&q,src,dst,&r)==MISMATCH);
    assert(r.fail_offset==AREA-4096+68 && r.expected==old && r.actual==(old^1));
    src[17]=old;
    q.op=COPY; assert(transfer(&q,src,dst,&r)==OK);
    q.op=VERIFY_COPY; assert(transfer(&q,src,dst,&r)==OK);
    dst[1023]^=1; assert(transfer(&q,src,dst,&r)==MISMATCH);
    assert(r.fail_offset==AREA-4);
    q.seed=~q.seed; q.op=FILL; assert(transfer(&q,src,dst,&r)==OK);
    assert(src[17]==~old);
    q.op=VERIFY; assert(transfer(&q,src,dst,&r)==OK);
    q.offset=AREA-4; q.length=8; assert(!valid(&q));
    q.offset=1; q.length=4; assert(!valid(&q));
    q.offset=0; q.length=BLOCK+4; assert(!valid(&q));
    q.op=PROBE; q.length=0; assert(valid(&q));
    q.mode=ICACHE; assert(valid(&q));
    q.mode=MMU_ICACHE; assert(valid(&q));
    q.mode=3; assert(!valid(&q));
    q.mode=BASELINE; q.seq=0; assert(!valid(&q));
    assert(descriptor(0)==0x0000140eu);
    assert(descriptor(0x1c)==0x01c00412u);
    assert(descriptor(0x47f)==0x47f01412u);
    assert(descriptor(0x480)==0x48001412u);
    assert(descriptor(0x57f)==0x57f01412u);
    assert(descriptor(0x580)==0 && descriptor(0x400)==0);
    assert(descriptor(0xfff)==0xfff01402u);
    unsigned mapped=0;
    for(unsigned i=0;i<4096;i++) {
        uint32_t d=descriptor(i);
        if(d) { assert((d&0xfff00000u)==(i<<20)); mapped++; }
    }
    assert(mapped==275u); /* SRAM + 16 MMIO + 257 DRAM + high ROM. */
    puts("MMU benchmark core and identity map tests passed");
    return 0;
}
#else
#define MMIO(a) (*(volatile uint32_t *)(uintptr_t)(a))
static inline void barrier(void) { __asm__ volatile("dsb sy" ::: "memory"); }
static uint64_t counter(void) {
    uint32_t lo, hi;
    __asm__ volatile("isb\n mrrc p15, 0, %0, %1, c14":"=r"(lo),"=r"(hi)::"memory");
    return ((uint64_t)hi<<32)|lo;
}
static uint32_t frequency(void) {
    uint32_t v;
    __asm__ volatile("mrc p15, 0, %0, c14, c0, 0":"=r"(v));
    return v;
}
static uint32_t sctlr(void) {
    uint32_t v;
    __asm__ volatile("mrc p15, 0, %0, c1, c0, 0":"=r"(v));
    return v;
}
static void set_sctlr(uint32_t v) {
    __asm__ volatile("dsb sy\n mcr p15, 0, %0, c1, c0, 0\n isb"::"r"(v):"memory");
}
static void invalidate_icache(void) {
    uint32_t zero=0;
    __asm__ volatile("dsb sy\n mcr p15, 0, %0, c7, c5, 0\n dsb sy\n isb"::"r"(zero):"memory");
}
static uint32_t read_cpsr(void) {
    uint32_t v; __asm__ volatile("mrs %0, cpsr":"=r"(v)); return v;
}
static uint32_t read_sp(void) {
    uint32_t v; __asm__ volatile("mov %0, sp":"=r"(v)); return v;
}
static uint32_t read_ttbr0(void) {
    uint32_t v; __asm__ volatile("mrc p15, 0, %0, c2, c0, 0":"=r"(v)); return v;
}
static uint32_t read_ttbcr(void) {
    uint32_t v; __asm__ volatile("mrc p15, 0, %0, c2, c0, 2":"=r"(v)); return v;
}
static uint32_t read_dacr(void) {
    uint32_t v; __asm__ volatile("mrc p15, 0, %0, c3, c0, 0":"=r"(v)); return v;
}
static void write_ttbr0(uint32_t v) {
    __asm__ volatile("mcr p15, 0, %0, c2, c0, 0\n isb"::"r"(v):"memory");
}
static void write_ttbcr(uint32_t v) {
    __asm__ volatile("mcr p15, 0, %0, c2, c0, 2\n isb"::"r"(v):"memory");
}
static void write_dacr(uint32_t v) {
    __asm__ volatile("mcr p15, 0, %0, c3, c0, 0\n isb"::"r"(v):"memory");
}
static void invalidate_tlb(void) {
    uint32_t z=0;
    __asm__ volatile("dsb sy\n mcr p15, 0, %0, c8, c7, 0\n dsb sy\n isb"::"r"(z):"memory");
}
static int make_table(void) {
    volatile uint32_t *p=(volatile uint32_t *)(uintptr_t)TABLE;
    for(uint32_t i=0;i<4096;i++) p[i]=descriptor(i);
    barrier();
    for(uint32_t i=0;i<4096;i++) if(p[i]!=descriptor(i)) return 0;
    return 1;
}
static int clocks(void) {
    return MMIO(0x01c20000)==0x90001300u && MMIO(0x01c20050)==0x00020003u &&
           MMIO(0x01c20028)==0x90041811u && MMIO(0x01c20054)==0x00002110u &&
           MMIO(0x01c2015c)==0x81000002u;
}
static int ready(void) {
    return MMIO(0x01c2004c)==0x91002d00u && MMIO(0x01c200f4)==0x80000003u &&
           (MMIO(0x01c20060)&0x4000u) && (MMIO(0x01c202c0)&0x4000u) &&
           MMIO(0x01c62000)==0x004318f4u && MMIO(0x01c63018)==1 &&
           (MMIO(0x01c63010)&0x0ff00001u)==1 && (MMIO(0x01c62094)&1);
}
void dram_test(void) {
    volatile const struct request *in=(volatile const struct request *)0x3000u;
    volatile struct result *r=(volatile struct result *)0x3040u;
    struct request q={in->magic,in->seq,in->op,in->offset,in->length,in->seed,in->mode};
    r->done=0; r->magic=RES_MAGIC; r->seq=q.seq; r->op=q.op; r->offset=q.offset;
    r->length=q.length; r->seed=q.seed; r->ticks_lo=0; r->ticks_hi=0;
    r->freq=0; r->sctlr=sctlr(); r->fail_offset=0; r->expected=0; r->actual=0; r->mode=q.mode;
    uint32_t saved=r->sctlr;
    uint32_t oldttbcr=read_ttbcr(), oldttbr0=read_ttbr0(), olddacr=read_dacr();
    uint32_t cpsr=read_cpsr(), sp=read_sp();
    r->active_sctlr=saved; r->restored_sctlr=saved;
    r->cpsr=cpsr; r->sp=sp; r->ttbr0=oldttbr0; r->ttbcr=oldttbcr; r->dacr=olddacr;
    r->active_ttbr0=oldttbr0; r->active_ttbcr=oldttbcr; r->active_dacr=olddacr;
    r->restored_ttbr0=oldttbr0; r->restored_ttbcr=oldttbcr; r->restored_dacr=olddacr;
    r->restored_cpsr=cpsr; r->table_check=0; r->probe_value=0;
    uint32_t status=BAD_REQUEST;
    uint64_t elapsed=0;
    int changed=0;
    if(!valid(&q)) goto out;
    status=NOT_READY;
    if(!ready()) goto out;
    status=CACHED;
    if(saved!=0x00c52878u) goto out; /* Exact measured SCTLR, M/C/I/TRE/AFE off. */
    status=CLOCK_CHANGED;
    if(!clocks()) goto out;
    r->freq=frequency();
    if(q.mode==MMU_ICACHE) {
        status=CPU_STATE;
        /* Short descriptors only; ARM privileged SVC/SYS, IRQ/FIQ masked,
         * stack fully within the identity-mapped low SRAM section. */
        if(oldttbcr!=0 || ((cpsr&0x1fu)!=0x13u && (cpsr&0x1fu)!=0x1fu) ||
           (cpsr&0xe0u)!=0xc0u || sp<0x3200u || sp>=0x100000u) goto out;
        status=TABLE_FAILED;
        if(!make_table()) goto out;
        r->table_check=1;
        invalidate_icache();
        invalidate_tlb();
        changed=1;
        write_ttbcr(0); write_ttbr0(TABLE); write_dacr(1);
        invalidate_tlb();
        r->active_ttbr0=read_ttbr0(); r->active_ttbcr=read_ttbcr(); r->active_dacr=read_dacr();
        status=MMU_FAILED;
        if(r->active_ttbr0!=TABLE || r->active_ttbcr!=0 || r->active_dacr!=1) goto restore;
        set_sctlr(saved|0x1001u);
        r->active_sctlr=sctlr();
        if(r->active_sctlr!=(saved|0x1001u)) goto restore;
        status=MMU_PROBE_FAILED;
        r->probe_value=MMIO(TABLE);
        if(r->probe_value!=descriptor(0) || !clocks() || !ready()) goto restore;
        r->table_check=2;
    } else if(q.mode==ICACHE) {
        invalidate_icache();
        changed=1;
        set_sctlr(saved|0x1000u);
        r->active_sctlr=sctlr();
        if(r->active_sctlr!=(saved|0x1000u)) {
            status=ICACHE_FAILED;
            goto restore;
        }
    }
    status=OK;
    if(q.op==PROBE) elapsed=counter();
    else {
        volatile uint32_t *src=(volatile uint32_t *)(uintptr_t)(SRC+q.offset);
        volatile uint32_t *dst=(volatile uint32_t *)(uintptr_t)(DST+q.offset);
        barrier();
        uint64_t start=counter();
        status=transfer(&q,src,dst,r);
        barrier(); /* Include drain of CPU writes. */
        elapsed=counter()-start;
    }
restore:
    if(changed) {
        set_sctlr(saved);
        if(sctlr()!=saved) {
            /* Never change the translation table while MMU disable is unconfirmed. */
            r->restored_sctlr=sctlr();
            r->status=RESTORE_FAILED;
            barrier();
            /* Do not return to BootROM in an unknown processor state. */
            for(;;) __asm__ volatile("nop");
        }
        invalidate_icache();
        if(q.mode==MMU_ICACHE) {
            invalidate_tlb();
            write_ttbr0(oldttbr0); write_ttbcr(oldttbcr); write_dacr(olddacr);
            invalidate_tlb();
        }
    }
    r->restored_sctlr=sctlr();
    r->restored_ttbr0=read_ttbr0(); r->restored_ttbcr=read_ttbcr(); r->restored_dacr=read_dacr();
    r->restored_cpsr=read_cpsr();
    if(r->restored_sctlr!=saved || r->restored_ttbr0!=oldttbr0 || r->restored_ttbcr!=oldttbcr ||
       r->restored_dacr!=olddacr || ((r->restored_cpsr^cpsr)&0x3ffu)) status=RESTORE_FAILED;
out:
    r->ticks_lo=(uint32_t)elapsed; r->ticks_hi=(uint32_t)(elapsed>>32);
    r->status=status; barrier(); r->done=DONE; barrier();
}
#endif
