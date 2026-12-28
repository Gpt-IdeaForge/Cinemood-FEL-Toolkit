#ifndef CFT_USB_STREAM_H
#define CFT_USB_STREAM_H
#include <stdint.h>
#define CFT_MAGIC 0x4b4c5542u
#define CFT_BUFFER (128u*1024u)
#define CFT_WORDS (CFT_BUFFER/4u)
#define CFT_MAX_MIB 128u
/* Same deterministic, non-constant sequence on device and host. */
static inline uint32_t stream_word(unsigned i){
 uint32_t x=(uint32_t)i*0x9e3779b9u+0x12345678u;
 x^=x>>16; x*=0x85ebca6bu; x^=x>>13;return x;
}
static inline unsigned stream_mode_ok(unsigned mode,unsigned mib,unsigned packet){
 return mode<=3&&mib&&mib<=CFT_MAX_MIB&&(packet==64||packet==512)&&((mode!=1&&mode!=3)||packet==512);
}
#endif
