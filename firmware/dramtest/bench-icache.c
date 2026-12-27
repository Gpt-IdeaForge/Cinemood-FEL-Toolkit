/* SPDX-License-Identifier: GPL-2.0-or-later
 * CINEMOOD IVI A33: baseline vs I-cache benchmark, executed from SRAM.
 * Changes only SCTLR.I transiently; restores SCTLR before returning to FEL.
 * No controller, clock, PMIC, USB or storage writes.
 */
#include <stdint.h>
#include <stddef.h>

#define AREA 0x08000000u
#define BLOCK 0x00800000u
#define SRC 0x48000000u
#define DST 0x50000000u
#define REQ_MAGIC 0x42525132u
#define RES_MAGIC 0x42454e32u
#define DONE 0x444f4e45u
enum { PROBE, FILL, VERIFY, COPY, VERIFY_COPY };
enum { OK, BAD_REQUEST, NOT_READY, CACHED, MISMATCH, CLOCK_CHANGED, ICACHE_FAILED, RESTORE_FAILED };
enum { BASELINE, ICACHE };

struct request { uint32_t magic, seq, op, offset, length, seed, mode; };
struct result {
    uint32_t magic, done, status, seq, op, offset, length, seed;
    uint32_t ticks_lo, ticks_hi, freq, sctlr, fail_offset, expected, actual, mode;
    uint32_t active_sctlr, restored_sctlr;
};
_Static_assert(sizeof(struct request)==28, "request ABI");
_Static_assert(sizeof(struct result)==72, "result ABI");

static int valid(const struct request *q) {
    if(q->magic!=REQ_MAGIC || !q->seq || q->op>VERIFY_COPY || q->mode>ICACHE) return 0;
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
    q.mode=2; assert(!valid(&q));
    q.mode=BASELINE; q.seq=0; assert(!valid(&q));
    puts("I-cache benchmark core tests passed");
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
    r->active_sctlr=saved; r->restored_sctlr=saved;
    uint32_t status=BAD_REQUEST;
    uint64_t elapsed=0;
    if(!valid(&q)) goto out;
    status=NOT_READY;
    if(!ready()) goto out;
    status=CACHED;
    if(saved & 0x1005u) goto out; /* Require original MMU, D-cache, I-cache off. */
    status=CLOCK_CHANGED;
    if(!clocks()) goto out;
    r->freq=frequency();
    if(q.mode==ICACHE) {
        invalidate_icache();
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
    if(q.mode==ICACHE) {
        set_sctlr(saved);
        invalidate_icache(); /* Do not leave stale SRAM code for FEL. */
    }
    r->restored_sctlr=sctlr();
    if(r->restored_sctlr!=saved) status=RESTORE_FAILED;
out:
    r->ticks_lo=(uint32_t)elapsed; r->ticks_hi=(uint32_t)(elapsed>>32);
    r->status=status; barrier(); r->done=DONE; barrier();
}
#endif
