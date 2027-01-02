#ifndef CFT_LED_H
#define CFT_LED_H
#include <stdint.h>
/* RGB active-low PL4=red, PL5=green, PL6=blue on the measured board.
 * Only their mux fields and data bits are owned; PL0/1 carry RSB. */
#define LED_MASK 0x70u
#define LED_MUX_MASK 0x07770000u
#define LED_OUTPUTS 0x01110000u
enum {LED_RED=0x10,LED_GREEN=0x20,LED_BLUE=0x40,LED_WHITE=0x70,LED_PURPLE=0x50,LED_YELLOW=0x30};
static inline uint32_t led_data(uint32_t old,unsigned color){return (old&~LED_MASK)|(LED_MASK&~color);}
static inline unsigned led_color(unsigned base,unsigned detached,unsigned writing,unsigned reading,unsigned failed){
 if(failed)return LED_YELLOW;
 if(writing)return LED_RED;
 if(detached)return LED_PURPLE;
 if(reading)return LED_GREEN;
 return base;
}
#endif
