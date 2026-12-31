#ifndef CFT_LED_H
#define CFT_LED_H
#include <stdint.h>
/* RGB active-low PL4=red, PL5=green, PL6=blue on the measured board.
 * Only their mux fields and data bits are owned; PL0/1 carry RSB. */
#define LED_MASK 0x70u
#define LED_MUX_MASK 0x07770000u
#define LED_OUTPUTS 0x01110000u
enum {LED_RED=0x10,LED_GREEN=0x20,LED_BLUE=0x40,LED_WHITE=0x70,LED_PURPLE=0x50,LED_YELLOW=0x30};
#define LED_INTERVAL 6000000u /* 250 ms, 24 MHz counter */
typedef struct {uint32_t at;unsigned activity,phase;} led_state;
static inline uint32_t led_data(uint32_t old,unsigned color){return (old&~LED_MASK)|(LED_MASK&~color);}
static inline unsigned led_color(led_state *s,uint32_t now,unsigned base,unsigned detached,unsigned writing,unsigned failed){
 unsigned normal=detached?LED_PURPLE:base;
 if((uint32_t)(now-s->at)>=LED_INTERVAL){
  s->at=now;
  if(failed)return LED_YELLOW;
  if(writing)s->activity|=LED_RED;
  s->phase^=1u;
  if(s->phase&&s->activity){unsigned c=s->activity&LED_RED?LED_RED:LED_GREEN;s->activity=0;return c;}
  return normal;
 }
 return 0x100u; /* no scheduled update */
}
#endif
