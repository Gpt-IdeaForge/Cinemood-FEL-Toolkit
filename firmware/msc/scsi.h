#ifndef CFT_SCSI_H
#define CFT_SCSI_H
#include <stdint.h>
#include <stddef.h>
#define CFT_BATCH 1u
#define CFT_MAX_TRANSFER (16u*1024u*1024u)
typedef struct {
    uint32_t blocks;
    uint8_t sense, asc, ascq, eject;
    char serial[20]; /* CFT + 16 hex characters + NUL */
} disk_t;
typedef struct {
    int (*send)(const uint8_t *, uint32_t); /* bulk IN, including zero packet */
    int (*recv)(uint8_t *, uint32_t);       /* exact bulk OUT bytes */
    int (*read)(uint32_t, uint32_t, uint8_t *); /* contiguous read-only SD blocks */
    unsigned packet;                     /* negotiated bulk max packet */
    int (*end_in)(void);                  /* STALL short data-IN; wait for ClearFeature */
} io_t;
/* Returns 0 with CSW sent; 1 if CSW phase error (reset recovery required);
 * -1 on a reset/transport failure; -2 invalid CBW,
 * requires BOT reset recovery. No block-write callback exists. */
extern uint8_t cft_batch[CFT_BATCH*512u];
int bot_command(disk_t *, const io_t *, const uint8_t *, unsigned);
#endif
