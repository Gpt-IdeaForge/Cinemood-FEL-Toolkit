#ifndef CFT_BOT_H
#define CFT_BOT_H
#include <stdint.h>
/* No block backend, no card, no writes. A removable SCSI LUN reports no medium. */
typedef struct {
 uint8_t data[64], csw[13], key, asc;
 uint32_t wire, actual, host;
 uint8_t in, status, stall_in, stall_out, reset_after;
} bot_t;
void bot_init(bot_t *b);
int bot_plan(bot_t *b,const uint8_t *cbw,unsigned n);
#endif
