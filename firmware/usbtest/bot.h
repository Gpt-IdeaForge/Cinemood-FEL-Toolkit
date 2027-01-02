#ifndef CFT_BOT_H
#define CFT_BOT_H
#include <stdint.h>
/* Stable identity; never encode medium presence or write protection in names. */
#define CFT_SCSI_VENDOR "Idea    "
#define CFT_SCSI_PRODUCT "Forge Disk      "
#define CFT_USB_MANUFACTURER "Idea Forge"
#define CFT_USB_PRODUCT "Idea Forge USB Disk"
/* Synthetic, immutable 16 MiB medium. No allocation proportional to capacity. */
#define CFT_DISK_BLOCKS 32768u
#define CFT_DISK_BLOCK_SIZE 512u
#define CFT_TEST_LBA 16u
#define CFT_TEST_MARKER "IdeaForge CFT synthetic read-only disk: LBA 16\r\n"
#define CFT_LAST_MARKER "IdeaForge CFT synthetic read-only disk: last LBA\r\n"
typedef struct {
 /* Largest metadata response is 36-byte INQUIRY; media data never lives here. */
 uint8_t data[36], csw[13], key, asc;
 uint8_t exit_cookie[8], exit_enabled, prevent;
 uint32_t wire, actual, host, read_lba, blocks;
 const uint8_t *medium;
 uint8_t *writable;
 uint8_t in, status, stall_in, stall_out, reset_after, read_blocks, write_blocks, eject, external, unavailable, external_rw, fua, flush;
} bot_t;
void bot_init(bot_t *b);
void bot_session(bot_t *b,const volatile char *cookie);
void bot_medium(bot_t *b,const uint8_t *medium,uint32_t blocks);
void bot_medium_external(bot_t *b,uint32_t blocks,unsigned unavailable);
void bot_read_failed(bot_t *b,uint32_t sent);
void bot_medium_external_rw(bot_t *b,uint32_t blocks,unsigned unavailable);
void bot_write_failed(bot_t *b,uint32_t received,uint32_t committed);
void bot_medium_rw(bot_t *b,uint8_t *medium,uint32_t blocks);
uint8_t *bot_write_payload(const bot_t *b,uint32_t offset,uint32_t n);
const uint8_t *bot_payload(const bot_t *b,uint32_t offset,uint32_t n);
int bot_plan(bot_t *b,const uint8_t *cbw,unsigned n);
uint8_t bot_byte(const bot_t *b,uint32_t offset);
#endif
