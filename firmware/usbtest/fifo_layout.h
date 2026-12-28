#ifndef CFT_FIFO_LAYOUT_H
#define CFT_FIFO_LAYOUT_H
/* A33 dynamic FIFO addresses in units of eight bytes. The working 0.5.3
 * Bulk layout reserves 1024 bytes for each HS bulk endpoint (DPB). */
#define CFT_TX_FIFO_ADDR 64u
static inline unsigned cft_fifo_size(unsigned packet){return packet==512u?0x16u:3u;}
static inline unsigned cft_rx_fifo_addr(unsigned packet){return packet==512u?192u:128u;}
#endif
