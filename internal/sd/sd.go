// Package sd performs a bounded, read-only SDHC/SDXC test on CINEMOOD IVI.
package sd

import (
 "bytes"
 "encoding/base64"
 "encoding/binary"
 _ "embed"
 "fmt"
 "hash/crc32"
 "time"
)

//go:embed probe.b64
var probe string

type Bus interface{
 Read32(uint32)(uint32,error)
 Write32(uint32,uint32)error
 RunSDProbe([]byte)([]byte,error)
}

const base=0x01c11000
const gateBit=0x400
const magic=0x53445233
var lbas=[3]uint32{0,16,2048}

type Sector struct{LBA,CRC32 uint32; MBR,BootMagic bool}
// BusMode is the MMC2 register readback from a live diagnostic operation.
type BusMode struct{Hz,Width,CCU,CLKCR,WidthReg,PLL uint32;Verified bool}
const pllAddr uint32=0x01c20028
const pllEnable uint32=1<<31
const pllLock uint32=1<<28
func pllRate(pll uint32)uint32{
 if pll&(1<<25)!=0{return 0} // bypass: not a usable PLL source
 return 12000000*((pll>>8&31)+1)*((pll>>4&3)+1)
}
func decodeMode(ccu,clk,wide uint32)BusMode{return decodeModePLL(ccu,clk,wide,0)}
func decodeModePLL(ccu,clk,wide,pll uint32)BusMode{
 m:=BusMode{CCU:ccu,CLKCR:clk,WidthReg:wide,PLL:pll}
 if ccu&0x80000000!=0&&clk&0x10000!=0{
  var source uint32
  switch (ccu>>24)&3{case 0:source=24000000;case 1:if pll&(pllEnable|pllLock)==pllEnable|pllLock{source=pllRate(pll)}}
  m.Hz=source/(1<<((ccu>>16)&3))/((ccu&15)+1)
  if ccu&(1<<30)!=0{m.Hz/=2}
  if div:=clk&255;div!=0{m.Hz/=2*div}
 }
 switch wide&3{case 0:m.Width=1;case 1:m.Width=4;case 2:m.Width=8}
 return m
}
func readMode(b Bus)(BusMode,error){
 c,e:=b.Read32(0x01c20090);if e!=nil{return BusMode{},e}
 k,e:=b.Read32(base+4);if e!=nil{return BusMode{},e}
 w,e:=b.Read32(base+0xc);if e!=nil{return BusMode{},e}
 var pll uint32
 if (c>>24)&3==1{pll,e=b.Read32(pllAddr);if e!=nil{return BusMode{},e}}
 return decodeModePLL(c,k,w,pll),nil
}
type Result struct{
 Status,Command,Attempts,R7,OCRQuery,OCR,RINT,RCA,LastLBA,Received uint32
 CID,CSD [16]byte
 Capacity uint64
 Sectors []Sector
 Details CardDetails
 Boot BootInfo
 Speeds []Speed
 ExtraFailure *ExtraFailure
 SpeedMismatch bool
 PLLStatus string
 HighSpeedStatus string
 SwitchCheck,SwitchResult [64]byte
 SwitchCheckValid,SwitchResultValid bool
 HandoffRestore [7]uint32 // Original CCU/GPIO state, passed only to SRAM gadget.
 HandoffClock, HandoffWidth uint32
 StartMode, EndMode BusMode
 HandoffStage string
}
func parse(b []byte)(Result,error){
 var r Result
 if len(b)!=0x700{return r,fmt.Errorf("invalid SD result length")}
 w:=func(off int)uint32{return binary.LittleEndian.Uint32(b[off:])}
 if w(0)!=magic{return r,fmt.Errorf("invalid SD result marker")}
 r.Status=w(4);r.Command=w(8);r.Attempts=w(12);r.R7=w(16);r.OCRQuery=w(20);r.OCR=w(28);r.RINT=w(32);r.LastLBA=w(40);r.RCA=w(48);r.Received=w(60)
 for i,off:=range []int{72,68,64,44}{binary.BigEndian.PutUint32(r.CID[i*4:],w(off))}
 for i,off:=range []int{88,84,80,76}{binary.BigEndian.PutUint32(r.CSD[i*4:],w(off))}
 if w(88)>>30==1{
  csize:=(w(84)&0x3f)<<16|w(80)>>16
  r.Capacity=(uint64(csize)+1)*512*1024
 }
 n:=w(92)
 if n>3||r.Status>13||r.Received>512||(r.Status==0&&(n!=3||r.Received!=512||r.Capacity==0)){return r,fmt.Errorf("inconsistent native SD result")}
 for i:=0;i<int(n);i++{
  s:=b[0x100+i*512:0x100+(i+1)*512]
  if i==1{r.Boot=bootHeader(s)}
  r.Sectors=append(r.Sectors,Sector{LBA:lbas[i],CRC32:crc32.ChecksumIEEE(s),MBR:s[510]==0x55&&s[511]==0xaa,BootMagic:bytes.Equal(s[4:12],[]byte("eGON.BT0"))})
 }
 return r,nil
}

type field struct{addr,mask,value uint32}
var fields=[]field{
 {0x01c20848,0x0ff00000,0x03300000},
 {0x01c2084c,0x0000ffff,0x00003333},
 {0x01c2085c,0x00ff3c00,0x00aa2800},
 {0x01c20864,0x00ff3c00,0x00551400},
 {0x01c20060,gateBit,gateBit},
 {0x01c202c0,gateBit,gateBit},
 {0x01c20090,0xffffffff,0x8002000e},
}
func Probe(b Bus)(Result,error){return probeCard(b,false,nil)}
// Handoff leaves the verified card selected at its fastest verified default-speed clock
// only after the terminal execution command was dispatched.
func Handoff(b Bus,fast bool,launch func(Result)(bool,error))(Result,error){
 if launch==nil{return Result{},fmt.Errorf("missing USB storage launcher")}
 return probeCard(b,fast,launch)
}
func probeCard(b Bus,fast bool,launch func(Result)(bool,error))(r Result,err error){
 r.HandoffStage="MMC2 setup"
 code,e:=base64.StdEncoding.DecodeString(probe);if e!=nil{return r,e}
 var old [7]uint32
 for i,f:=range fields{old[i],e=b.Read32(f.addr);if e!=nil{return r,e}}
 if old[4]&gateBit!=0||old[5]&gateBit!=0||old[6]!=0||old[0]&fields[0].mask!=0x07700000||old[1]&fields[1].mask!=0x7777{
  return r,fmt.Errorf("MMC2/PC pins not in the expected reset state; no MMC changes")
 }
 // Restore the exact previous register values. A poisoned FEL session
 // refuses further transfers, including these restores.
 changed,handed:=false,false
 var pllOld uint32
 pllChanged:=false
 defer func(){
  if !changed||handed{return}
  for _,i:=range []int{5,6,4,0,1,2,3}{
   if x:=b.Write32(fields[i].addr,old[i]);x!=nil{err=fmt.Errorf("MMC2 restore: %w (previous result: %v)",x,err);return}
   got,x:=b.Read32(fields[i].addr)
   if x!=nil||got!=old[i]{err=fmt.Errorf("MMC2 restore verification failed at 0x%08X: %v",fields[i].addr,x);return}
  }
  // The MMC2 module is gated/restored before disabling a PLL we enabled.
  if pllChanged{
   if x:=b.Write32(pllAddr,pllOld);x!=nil{err=fmt.Errorf("PLL restore: %w (previous result: %v)",x,err);return}
   got,x:=b.Read32(pllAddr)
   if x!=nil||got&^pllLock!=pllOld&^pllLock{err=fmt.Errorf("PLL restore verification failed: %v",x)}
  }
 }()
 changed=true
 for i,f:=range fields{if e=b.Write32(f.addr,(old[i]&^f.mask)|f.value);e!=nil{return r,e}}
 clk,e:=b.Read32(fields[6].addr);if e!=nil{return r,e}
 if clk!=fields[6].value{return r,fmt.Errorf("MMC2 clock readback mismatch")}
 wr:=func(off,v uint32)error{return b.Write32(base+off,v)}
 waitClear:=func(off,mask uint32)error{
  end:=time.Now().Add(5*time.Second)
  for{
   v,e:=b.Read32(base+off);if e!=nil{return e}
   if v&mask==0{return nil}
   if time.Now().After(end){return fmt.Errorf("MMC2 timeout at 0x%02X: 0x%08X",off,v)}
   time.Sleep(20*time.Millisecond)
  }
 }
 update:=func()error{
  if e:=wr(0x18,0x80202000);e!=nil{return e}
  if e:=waitClear(0x18,0x80000000);e!=nil{return e}
  v,e:=b.Read32(base+0x38);if e!=nil{return e}
  return wr(0x38,v)
 }
 if e=wr(0,7);e!=nil{return r,e}
 if e=waitClear(0,7);e!=nil{return r,e}
 if e=wr(4,0);e!=nil{return r,e}
 if e=update();e!=nil{return r,e}
 for _,f:=range [][2]uint32{{8,0xffffffff},{0xc,0},{0x30,0},{0x38,0xffffffff},{4,0x10000}}{if e=wr(f[0],f[1]);e!=nil{return r,e}}
 if e=update();e!=nil{return r,e}
 v,e:=b.Read32(base+4);if e!=nil{return r,e}
 if v&0x300ff!=0x10000{return r,fmt.Errorf("MMC2 card clock not enabled")}
 time.Sleep(250*time.Millisecond)
 r.HandoffStage="SD initialization / CMD17"
 data,e:=b.RunSDProbe(code);if e!=nil{return r,e}
 r,e=parse(data);r.HandoffStage="SD initialization / CMD17";if e!=nil||r.Status!=0{return r,e}
 r.StartMode,e=readMode(b);if e!=nil{return r,e}
 if r.StartMode.Hz!=400000||r.StartMode.Width!=1{return r,fmt.Errorf("initial MMC2 mode mismatch: %d Hz / %d bits",r.StartMode.Hz,r.StartMode.Width)}
 r.StartMode.Verified=true;r.EndMode=r.StartMode
 pllReady:=false
 changeClock:=func(hz uint32)error{
   var value uint32
   switch hz{
   case 400000:value=fields[6].value
   case 12000000:value=0x80000001
   case 24000000:value=0x80000000
   // PLL_PERIPH 600 MHz, old clock mode. 25 MHz = /2/12, 50 MHz = /12.
   // Legacy sunxi phase settings: sample 5/output 0 at 25 MHz,
   // sample 4/output 3 at 50 MHz (not an empirical tuning result).
   case 25000000:if !pllReady{return fmt.Errorf("PLL clock unavailable")};value=0x8151000b
   case 50000000:if !pllReady{return fmt.Errorf("PLL clock unavailable")};value=0x8140030b
   default:return fmt.Errorf("unsupported test clock")
   }
   if e:=wr(4,0);e!=nil{return e}
   if e:=update();e!=nil{return e}
   if e:=b.Write32(fields[6].addr,value);e!=nil{return e}
   got,e:=b.Read32(fields[6].addr);if e!=nil{return e}
   if got!=value{return fmt.Errorf("MMC2 clock readback mismatch")}
   if e=wr(4,0x10000);e!=nil{return e}
   if e=update();e!=nil{return e}
   got,e=b.Read32(base+4);if e!=nil{return e}
   if got&0x300ff!=0x10000{return fmt.Errorf("MMC2 clock update failed")}
   return nil
  }
 if launch!=nil{
  r.HandoffClock,r.HandoffWidth=400000,1
  r.HandoffRestore=old
  if r.TransferHz()>=12000000{
   extra,ok:=b.(extraBus);if !ok{return r,fmt.Errorf("readback helper unavailable")}
   detail,e:=base64.StdEncoding.DecodeString(detailCode);if e!=nil{return r,e}
   rca:=r.RCA&0xffff0000
   if fast{
   r.HandoffStage="SCR / SD status"
   // Read SCR before switching to four bits. No SD data is written.
   data,_,e:=extra.RunSDExtra(detail,0,rca,0,0);if e!=nil{return r,e}
   x,e:=parseExtra(data);if e!=nil{return r,e}
   if x.status!=0||x.valid!=7{return r,fmt.Errorf("SD register read failed (CMD%d status %d)",x.command,x.status)}
   if x.scr[1]&4!=0{
    r.HandoffStage="ACMD6 width switch"
    data,_,e=extra.RunSDExtra(detail,2,rca,0,0);if e!=nil{return r,e}
    x,e=parseExtra(data);if e!=nil{return r,e}
    if x.status!=0||x.valid!=8{return r,fmt.Errorf("SD bus width switch failed (CMD%d status %d)",x.command,x.status)}
    r.HandoffWidth=4
   }
   }
   hz:=uint32(12000000)
   if fast&&r.TransferHz()>=24000000{hz=24000000}
   r.HandoffStage="MMC2 clock switch"
   if e=changeClock(hz);e!=nil{return r,e}
   r.HandoffStage="CMD17 CRC readback"
   // Verify the exact clock/bus mode the USB gadget will inherit.
   check,_,e:=extra.RunSDExtra(detail,1,rca,0,512);if e!=nil{return r,e}
   x,e:=parseExtra(check);if e!=nil{return r,e}
   if x.status!=0||x.blocks!=1||x.lastBytes!=512{return r,fmt.Errorf("%d Hz SD readback failed (CMD%d status %d)",hz,x.command,x.status)}
   if _,e=firstSectorCRC(&r,0,x.first[:]);e!=nil{return r,e}
   r.HandoffClock=hz
  }
  r.HandoffStage="MMC2 mode readback"
  r.EndMode,e=readMode(b);if e!=nil{return r,e}
  if r.EndMode.Hz!=r.HandoffClock||r.EndMode.Width!=r.HandoffWidth{return r,fmt.Errorf("MMC2 mode readback mismatch: %d Hz / %d bits",r.EndMode.Hz,r.EndMode.Width)}
  r.EndMode.Verified=true
  r.HandoffStage="SD handoff ready"
  handed,e=launch(r)
  return r,e
 }
 if extra,ok:=b.(extraBus);ok{
  // Only for standalone SD diagnostics. Never retune a shared PLL.
  // If disabled and already configured to its documented 600 MHz nominal
  // rate, enable it temporarily; otherwise skip PLL-based test modes.
  pllOld,e=b.Read32(pllAddr);if e!=nil{return r,e}
  if pllRate(pllOld)!=600000000{
   r.PLLStatus="not-600mhz"
  }else{
   if pllOld&pllEnable==0{
    pllChanged=true
    if e=b.Write32(pllAddr,pllOld|pllEnable);e!=nil{return r,e}
   }
   deadline:=time.Now().Add(time.Second)
   for{
    v,e:=b.Read32(pllAddr);if e!=nil{return r,e}
    if v&(pllEnable|pllLock)==pllEnable|pllLock&&pllRate(v)==600000000{pllReady=true;r.PLLStatus="locked";break}
    if time.Now().After(deadline){r.PLLStatus="unlocked";break}
    time.Sleep(20*time.Millisecond)
   }
  }
  e=extend(&r,extra,changeClock,func()(BusMode,error){return readMode(b)},pllReady)
  if e!=nil{return r,e}
  r.EndMode,e=readMode(b);if e!=nil{return r,e}
  if len(r.Speeds)>0{
   last:=r.Speeds[len(r.Speeds)-1]
   r.EndMode.Verified=r.ExtraFailure==nil&&!r.SpeedMismatch&&r.EndMode.Hz==last.Hz&&r.EndMode.Width==last.Width
  }
 }
 return r,e
}
