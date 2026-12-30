#ifndef CFT_MSC_TIMEOUT_H
#define CFT_MSC_TIMEOUT_H
#include <stdint.h>
/* 24 MHz monotonic counter, wraps every ~179 seconds. USB transfer/chunk
 * and receive-idle budget, not the independent SD programming timeout. */
#define CFT_MSC_HOST_WAIT (30u*24000000u)
static inline unsigned msc_host_wait_expired(uint32_t now,uint32_t since){
 return now-since>=CFT_MSC_HOST_WAIT;
}
#endif
