#ifndef CFT_KEYHOLD_H
#define CFT_KEYHOLD_H
#include <stdint.h>
/* Board-specific LRADC: 0x29 is Right; 0x3f is idle.
 * 751 distinct data-ready samples at 250 Hz span at least ~3 seconds.
 * Lost events can delay the trigger but cannot make it earlier. */
#define CFT_RIGHT_SAMPLES 751u
#define CFT_KEY_DATA 1u
#define CFT_KEY_UP 16u
typedef struct { unsigned armed, samples, latched; } keyhold_t;
int keyhold_poll(keyhold_t *k, unsigned pending, unsigned raw);
#endif
