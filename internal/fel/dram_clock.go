package fel

import (
 "fmt"
 "strings"
 "time"
)

// Exact cold BootROM FEL snapshot measured on CINEMOOD IVI with the SD card
// removed, and independently with an incomplete/damaged boot image. It is not
// permission to initialize arbitrary A33 boards or intermediate clock states.
var directFEL=[]dramReg{
 {0x01c20000,^uint32(0),0x90001300}, {0x01c20020,^uint32(0),0x00001000},
 {0x01c20028,^uint32(0),0x00041811}, {0x01c2004c,^uint32(0),0x00001800},
 {0x01c20050,^uint32(0),0x00020003}, {0x01c20054,^uint32(0),0x00002110},
 {0x01c20060,^uint32(0),0x01000000}, {0x01c202c0,^uint32(0),0x01000000},
 {0x01c200f4,^uint32(0),0x00000001}, {0x01c200f8,^uint32(0),0x00000030},
 {0x01c200fc,^uint32(0),0x80000000}, {0x01c2015c,^uint32(0),0x00000000},
}

type dramRegisters interface{
 Read32(uint32)(uint32,error)
 Write32(uint32,uint32)error
}

func clockSnapshot(m dramRegisters)(map[uint32]uint32,error){
 values:=make(map[uint32]uint32,len(directFEL))
 for _,r:=range directFEL{
  v,e:=m.Read32(r.addr);if e!=nil{return nil,fmt.Errorf("CCU read %08X: %w",r.addr,e)}
  values[r.addr]=v
 }
 return values,nil
}
func matchesSnapshot(values map[uint32]uint32,profile []dramReg)bool{
 for _,r:=range profile{v,ok:=values[r.addr];if !ok||v&r.mask!=r.value{return false}}
 return true
}
func snapshotString(values map[uint32]uint32)string{
 var b strings.Builder
 for _,r:=range directFEL{fmt.Fprintf(&b,"\r\nCCU %08X = %08X",r.addr,values[r.addr])}
 return b.String()
}
func clockWriteVerified(m dramRegisters,a,v uint32)error{
 if e:=m.Write32(a,v);e!=nil{return fmt.Errorf("CCU write %08X: %w",a,e)}
 got,e:=m.Read32(a);if e!=nil{return fmt.Errorf("CCU verify %08X: %w",a,e)}
 if got!=v{return fmt.Errorf("CCU %08X readback %08X (expected %08X)",a,got,v)}
 return nil
}

// A33 User Manual rev 1.1, CCU: PLL_DDR0=0x020, PLL_PERIPH=0x028,
// BUS_CLK_GATING0=0x060, BUS_SOFT_RST0=0x2c0, MBUS_CLK=0x15c.
// PLL_PERIPH factors are already the documented 600 MHz defaults. Enable
// only bit 31; bit 28 is hardware LOCK, never written. Do not select this PLL
// as an MBUS source until confirmed locked. PLL_DDR0 remains disabled; set
// its inactive fields to the value expected by the tested DRAM helper, without
// asserting ENABLE or UPDATE. Divider/source are set with MBUS gate off and
// verified before enabling. The wait exceeds the manual's 16 clock cycles.
// No CPU frequency, DRAM/PMIC voltage, USB, MMC2 or SD commands are changed.
func normalizeDirectFEL(m dramRegisters,wait func(time.Duration))error{
 const pll=0x01c20028
 if e:=m.Write32(pll,0x80041811);e!=nil{return fmt.Errorf("PLL_PERIPH enable: %w",e)}
 locked:=false
 for i:=0;i<20;i++{
  wait(10*time.Millisecond)
  v,e:=m.Read32(pll);if e!=nil{return fmt.Errorf("PLL_PERIPH lock read: %w",e)}
  if v==0x90041811{locked=true;break}
  if v!=0x80041811{return fmt.Errorf("unexpected PLL_PERIPH readback %08X",v)}
 }
 if !locked{return fmt.Errorf("PLL_PERIPH lock timeout (600 MHz)")}
 for _,w:=range []struct{a,v uint32}{
  {0x01c20020,0x00000003}, // inactive DDR0, compatible with unchanged SRAM helper
  {0x01c20060,0x01000040}, // DMA AHB gate, all other bits unchanged
  {0x01c202c0,0x01000040}, // release DMA reset
  {0x01c2015c,0x01000002}, // PLL_PERIPH(2X)/3, MBUS gate still off
  {0x01c2015c,0x81000002}, // enable the measured MBUS clock profile
 }{
  if e:=clockWriteVerified(m,w.a,w.v);e!=nil{return e}
  wait(time.Millisecond)
 }
 return nil
}

// Classify the entire CCU snapshot before touching clock controls. Reuse the
// exact v0.6.4 cold/warm checks and the unchanged tested DRAM binary.
// Only the new exact direct-FEL snapshot is eligible for normalization.
func prepareDRAMClocks(m dramRegisters,wait func(time.Duration))(mode string,cold bool,err error){
 values,e:=clockSnapshot(m);if e!=nil{return "",false,e}
 if matchesSnapshot(values,directFEL){
  mode="FEL profile: direct BootROM"
  if e=normalizeDirectFEL(m,wait);e!=nil{return mode,false,fmt.Errorf("direct FEL clock init: %w; cold power-cycle before retry",e)}
  values,e=clockSnapshot(m);if e!=nil{return mode,false,e}
  if !matchesSnapshot(values,cpuProfile)||!matchesSnapshot(values,coldDRAM){
   return mode,false,fmt.Errorf("direct FEL post-init CCU mismatch; cold power-cycle before retry%s",snapshotString(values))
  }
  return mode+"; PLL_PERIPH 600 MHz locked, DMA and MBUS enabled",true,nil
 }
 if matchesSnapshot(values,cpuProfile){
  if matchesSnapshot(values,coldDRAM){return "FEL profile: established cold",true,nil}
  // The gates and DDR PLL/clock are checked before any controller read.
  warm,e:=matchDRAM(m,warmDRAM);if e!=nil{return "",false,e}
  if warm{return "FEL profile: established warm",false,nil}
 }
 return "",false,fmt.Errorf("unrecognized CPU/DRAM profile; cold power-cycle before retry%s",snapshotString(values))
}
