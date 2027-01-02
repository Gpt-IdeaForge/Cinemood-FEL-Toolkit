/* A33 MMC2 read-only diagnostic: bounded descriptor chains in verified DRAM. */
#ifndef CFT_SD_IDMA_H
#define CFT_SD_IDMA_H
#include <stdint.h>
#define SD_REF 0x48000000u
#define SD_A 0x49000000u
#define SD_B 0x4b000000u
#define SD_DESC 0x4d000000u
#define SD_GUARD 512u
#define SD_REF_BYTES (128u*1024u)
#define SD_TEST_BYTES (16u*1024u*1024u)
#define SD_CHUNK (1024u*1024u)
#define SD_SEG 32768u
/* The standalone read-only diagnostic keeps its tested 1 MiB transfers.
 * MSC opts into a larger chain without changing the diagnostic ABI. */
#ifndef SD_TRANSFER_MAX
#define SD_TRANSFER_MAX SD_CHUNK
#endif
#define SD_DESC_MAX (SD_TRANSFER_MAX/SD_SEG)
_Static_assert(SD_TRANSFER_MAX%SD_SEG==0 && SD_DESC_MAX<=128,"IDMA chain bound");
#define SD_MAGIC 0x36414453u
#define SD_CFG_MAGIC 0x36474643u
#define SD_RESULT_ADDR 0x4800u
#define SD_CONFIG_ADDR 0x4700u
#define SD_REF_CLOCK 0x80000000u
#define SD_PLL_PROFILE 0x90041811u
#define SD_CLOCK50(sample) (0x8100030bu | ((uint32_t)(sample)<<20))
#define SD_SAMPLE_PHASE 3u
#define SD_FIXED_CLOCK SD_CLOCK50(SD_SAMPLE_PHASE)
#define SD_RINT_ERR 0xbfc2u
#define SD_IDST_ERR 0x634u
#define SD_OWN 0x80000000u
#define SD_CES 0x40000000u
#define SD_DESC_CHAIN 0x10u
#define SD_DESC_FIRST 8u
#define SD_DESC_LAST 4u
#define SD_DESC_END 32u
#define SD_DESC_NOIRQ 2u
struct sd_desc {uint32_t flags,bytes,buf,next;};
static inline unsigned sd_range(uint32_t lba,uint32_t bytes,uint32_t last){
 return bytes&&bytes<=SD_TRANSFER_MAX&&!(bytes&511u)&&lba<=last&&(bytes/512u-1u)<=last-lba;
}
static inline unsigned sd_buffer(uint32_t dst,uint32_t bytes){
 if(!bytes||bytes>SD_TRANSFER_MAX||(dst&511u))return 0;
 return (dst>=SD_A&&dst-SD_A<=SD_TEST_BYTES-bytes)||(dst>=SD_B&&dst-SD_B<=SD_TEST_BYTES-bytes);
}
static inline unsigned sd_descriptors(volatile struct sd_desc *d,uint32_t dst,uint32_t bytes){
 if(!sd_buffer(dst,bytes))return 0;
 unsigned n=(bytes+SD_SEG-1)/SD_SEG;
 for(unsigned k=0;k<n;k++){
  uint32_t len=bytes>SD_SEG?SD_SEG:bytes;
  d[k].flags=SD_OWN|SD_DESC_CHAIN|(k?0:SD_DESC_FIRST)|(k+1==n?SD_DESC_LAST|SD_DESC_END:SD_DESC_NOIRQ);
  d[k].bytes=len;d[k].buf=dst+k*SD_SEG;d[k].next=k+1==n?0:SD_DESC+16u*(k+1);
  bytes-=len;
 }
 return n;
}
struct sd_trial {uint32_t clock,status,rint,idst,r1,desc;};
struct sd_result {uint32_t magic,status,stage,lastcmd,rint,idst,r1,desc,clock,width,pll,hs,mask,phase,bytes,ticks1,ticks2,crc,crc0,crc16,crc2048,refcrc,cleanup,tries;
 uint8_t check[64],sw[64];struct sd_trial trial[8];
 /* Preserve original failure and expose independent cleanup diagnostics. */
 uint32_t done1,done2,fail_lba,recovery,rec_clock,rec_cmd,rec_irq,rec_r1,rec_status,handoff;
};
_Static_assert(sizeof(struct sd_result)<=0x200,"SD result exceeds SRAM slot");
#endif
