#ifndef CFT_SCSI_H
#define CFT_SCSI_H
#include <stdint.h>
#include <stddef.h>
#define CFT_MAX_TRANSFER (16u*1024u*1024u)
typedef struct {
    uint32_t blocks;
    uint8_t sense, asc, ascq;
    char serial[19]; /* CFT + 16 hex characters, no NUL necessary */
} disk_t;
typedef struct {
    int (*send)(const uint8_t *, uint32_t); /* bulk IN, including zero packet */
    int (*recv)(uint8_t *, uint32_t);       /* exact bulk OUT bytes */
    int (*read)(uint32_t, uint8_t *);        /* single read-only SD block */
} io_t;
/* Returns 0 with CSW sent; -1 on a reset/transport failure; -2 invalid CBW,
 * requires BOT reset recovery. No block-write callback exists. */
int bot_command(disk_t *, const io_t *, const uint8_t *, unsigned);
#endif
