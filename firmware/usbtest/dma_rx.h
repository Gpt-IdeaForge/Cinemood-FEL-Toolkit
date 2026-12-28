#ifndef CFT_USB_DMA_RX_H
#define CFT_USB_DMA_RX_H
/* A33 internal DMA channel: direction bit 4 = RX, endpoint 2.
 * Vendor SUN8IW5 sunxi_udc_dma_set_config and __USBC_Dev_Rx_ConfigEpDma:
 * RXCSR[15] AUTO_CLEAR, [13] DMA_REQ_EN, [11] DMA_REQ_MODE.
 * Toggle mode after enabling to generate the initial request even for an
 * already resident packet. High-byte writes preserve RXPKTRDY in low byte. */
#define CFT_DMA_RX_CONFIG ((512u<<16)|0x12u)
#define CFT_RXCSR_ERRORS 0x010cu
static inline void dma_rx_enable(void){
 sel(2);R8(RXCSR+1)=0x08;barrier();
 R8(RXCSR+1)=0xa8;barrier();
 R8(RXCSR+1)=0xa0;barrier();
 R8(RXCSR+1)=0xa8;barrier();
}
static inline void dma_rx_disable(void){
 sel(2);R8(RXCSR+1)=0x08;barrier();
 R8(RXCSR+1)=0;barrier();
}
#endif
