#ifndef CFT_MSC_LIFECYCLE_H
#define CFT_MSC_LIFECYCLE_H
/* Power loss detection is separate from logical USB configuration. A
 * standard eject/STOP, USB suspend/reset or cable loss never requests FEL. */
enum {MSC_LINK_NONE,MSC_LINK_ATTACH,MSC_LINK_DETACH};
static inline unsigned msc_link_action(unsigned offline,unsigned vbus,unsigned drained){
 if(!offline&&!vbus)return MSC_LINK_DETACH;
 if(offline&&vbus&&drained)return MSC_LINK_ATTACH;
 return MSC_LINK_NONE;
}
#endif
