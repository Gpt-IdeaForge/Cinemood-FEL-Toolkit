package sd

import (
 "encoding/base64"
 "encoding/binary"
 _ "embed"
 "fmt"
 "hash/crc32"
 "time"
)

//go:embed detail.b64
var detailCode string

type extraBus interface{
 RunSDExtra([]byte,uint32,uint32,uint32,uint32)([]byte,time.Duration,error)
}

type CardDetails struct{
 Status uint32
 StatusValid,SCRValid,SSRValid bool
 SCR [8]byte
 SSR [64]byte
}
type BootInfo struct{
 Present,Checked,Valid bool
 Length,Stored,Calculated uint32
}
type Speed struct{
 Hz,Width,Bytes uint32
 Elapsed time.Duration
 Sum,FirstCRC uint32
 HighSpeed bool
 Mode BusMode
}
func(s Speed) KBps()float64{
 if s.Elapsed<=0{return 0}
 return float64(s.Bytes)/1000/s.Elapsed.Seconds()
}
type ExtraFailure struct{
 Stage string
 Status,Command,IRQ,Response,Blocks uint32
}
type extraResult struct{
 status,command,blocks,response,irq,lastBytes,sum,cardStatus,valid uint32
 scr [8]byte
 ssr [64]byte
 switchStatus [64]byte
 first [512]byte
}
func parseExtra(b []byte)(extraResult,error){
 var r extraResult
 if len(b)!=0x700||binary.LittleEndian.Uint32(b)!=magic{return r,fmt.Errorf("invalid extended SD result")}
 w:=func(off int)uint32{return binary.LittleEndian.Uint32(b[off:])}
 r.status=w(4);r.command=w(8);r.blocks=w(12);r.response=w(16);r.irq=w(20);r.lastBytes=w(24);r.sum=w(28);r.cardStatus=w(32);r.valid=w(36)
 if r.status>14||r.valid&^31!=0||r.lastBytes>512||r.blocks>4096{return r,fmt.Errorf("inconsistent extended SD result")}
 copy(r.scr[:],b[0x100:0x108]);copy(r.ssr[:],b[0x110:0x150]);copy(r.first[:],b[0x300:0x500]);copy(r.switchStatus[:],b[0x180:0x1c0])
 return r,nil
}

// Bits extracts a standard SD register field whose bit zero is the LSB of
// the last byte. The card wire order is preserved for CID/CSD/SCR/SSR.
func Bits(data []byte,high,low int)uint32{
 if low<0||high<low||high>=len(data)*8||high-low>=32{return 0}
 var n uint32
 for i:=high;i>=low;i--{n=n<<1|uint32((data[len(data)-1-i/8]>>uint(i%8))&1)}
 return n
}
func(r Result) Product()string{return printable(r.CID[3:8])}
func(r Result) OEM()string{return printable(r.CID[1:3])}
func printable(b []byte)string{
 out:=make([]byte,len(b))
 for i,x:=range b{if x>=32&&x<=126{out[i]=x}else{out[i]='?'}}
 return string(out)
}
// TransferHz is the default-speed CSD TRAN_SPEED ceiling, not a benchmark.
func(r Result) TransferHz()uint32{
 code:=r.CSD[3]
 units:=[]uint32{100000,1000000,10000000,100000000}
 mantissa:=[]uint32{0,10,12,13,15,20,25,30,35,40,45,50,55,60,70,80}
 if code&7>=4||code&0x80!=0{return 0}
 return units[code&7]/10*mantissa[(code>>3)&15]
}
func(r Result) CapacityType()string{
 if r.Capacity<=32*1024*1024*1024{return "SDHC"}
 return "SDXC"
}
func(r Result) CardDate()(int,int){return 2000+int(Bits(r.CID[:],19,12)),int(Bits(r.CID[:],11,8))}
func(r Result) CardSerial()uint32{return binary.BigEndian.Uint32(r.CID[9:13])}
func(r CardDetails) Width4()bool{return r.SCRValid&&r.SCR[1]&4!=0}

const bootStamp uint32=0x5f0a6c39
const maxBootBytes uint32=256*1024
func bootHeader(data []byte)BootInfo{
 var b BootInfo
 if len(data)<20||string(data[4:12])!="eGON.BT0"{return b}
 b.Present=true;b.Stored=binary.LittleEndian.Uint32(data[12:]);b.Length=binary.LittleEndian.Uint32(data[16:])
 return b
}
func(b BootInfo) eligible(capacity uint64)bool{
 return b.Present&&b.Length>=32&&b.Length%4==0&&b.Length<=maxBootBytes&&uint64(16*512)+uint64(b.Length)<=capacity
}
func(b *BootInfo) verify(sum uint32){
 b.Checked=true;b.Calculated=sum-b.Stored+bootStamp;b.Valid=b.Stored==b.Calculated
}

// Reject impossible transfer speeds instead of presenting a bogus benchmark.
func checkSpeedTiming(hz,width,n uint32,t time.Duration)error{
 if t<=0||hz==0||(width!=1&&width!=4)||n==0{return fmt.Errorf("invalid benchmark duration or configuration")}
 // Allow a small oscillator/host measurement tolerance only.
 maxBytesPerSecond:=float64(hz)*float64(width)/8
 if float64(n)/t.Seconds()>maxBytesPerSecond*1.02{
  return fmt.Errorf("invalid benchmark timing: %d bytes in %.6f s exceeds nominal SD bus limit %.0f bytes/s",n,t.Seconds(),maxBytesPerSecond)
 }
 return nil
}
func firstSectorCRC(r *Result,lba uint32,data []byte)(uint32,error){
 got:=crc32.ChecksumIEEE(data)
 for _,s:=range r.Sectors{
  if s.LBA==lba{
   if s.CRC32!=got{return got,fmt.Errorf("readback CRC32 mismatch at LBA %d: expected %08X, got %08X",lba,s.CRC32,got)}
   return got,nil
  }
 }
 return got,fmt.Errorf("no reference CRC32 for LBA %d",lba)
}
func extend(r *Result,b extraBus,changeClock func(uint32)error,modeRead func()(BusMode,error),pllReady bool)error{
 code,e:=base64.StdEncoding.DecodeString(detailCode);if e!=nil{return e}
 rca:=r.RCA&0xffff0000
 if rca==0{return fmt.Errorf("invalid assigned RCA")}
 exec:=func(stage string,mode,lba,n uint32)(extraResult,time.Duration,error){
  data,t,e:=b.RunSDExtra(code,mode,rca,lba,n)
  if e!=nil{return extraResult{},t,fmt.Errorf("%s: %w",stage,e)}
  x,e:=parseExtra(data);if e!=nil{return x,t,e}
  if x.status!=0{
   r.ExtraFailure=&ExtraFailure{stage,x.status,x.command,x.irq,x.response,x.blocks}
   return x,t,nil
  }
  switch mode{
  case 0:if x.valid!=7{return x,t,fmt.Errorf("incomplete card register result")}
  case 1:if x.blocks!=(n+511)/512||x.lastBytes!=512{return x,t,fmt.Errorf("incomplete read result")}
  case 2,5:if x.valid!=8{return x,t,fmt.Errorf("unconfirmed card bus width")}
  case 3,4:if x.valid!=16||x.lastBytes!=64{return x,t,fmt.Errorf("incomplete CMD6 switch status")}
  }
  return x,t,nil
 }
 // This is a separate stage after the already-tested basic CMD17 probe.
 x,_,e:=exec("registers",0,0,0);if e!=nil{return e}
 r.Details=CardDetails{Status:x.cardStatus,StatusValid:x.valid&1!=0,SCRValid:x.valid&2!=0,SSRValid:x.valid&4!=0,SCR:x.scr,SSR:x.ssr}
 if r.ExtraFailure!=nil{return nil}
 if r.Boot.eligible(r.Capacity){
  x,_,e=exec("boot0",1,16,r.Boot.Length);if e!=nil{return e}
  if r.ExtraFailure!=nil{return nil}
  if _,e=firstSectorCRC(r,16,x.first[:]);e!=nil{return e}
  r.Boot.verify(x.sum)
 }
 // Compare identical ranges across every verified mode, including width and
 // timing changes. Always check LBA 0 independently against the basic probe.
 sums:=map[uint32]uint32{}
 benchmark:=func(hz,width,n uint32,hs bool)error{
  stage:=fmt.Sprintf("benchmark %d Hz / %d bit / HS=%t",hz,width,hs)
  if uint64(n)>r.Capacity{return fmt.Errorf("benchmark outside advertised capacity")}
  m,e:=modeRead();if e!=nil{return e}
  if m.Hz!=hz||m.Width!=width{return fmt.Errorf("MMC2 mode mismatch: expected %d Hz / %d bit, read %d Hz / %d bit",hz,width,m.Hz,m.Width)}
  x,t,e:=exec(stage,1,0,n);if e!=nil{return e}
  if r.ExtraFailure!=nil{return nil}
  crc,e:=firstSectorCRC(r,0,x.first[:]);if e!=nil{return e}
  if e=checkSpeedTiming(hz,width,n,t);e!=nil{return e}
  if ref,ok:=sums[n];ok&&ref!=x.sum{
   r.SpeedMismatch=true
   return fmt.Errorf("%s: sample checksum mismatch (expected %08X, got %08X)",stage,ref,x.sum)
  }
  sums[n]=x.sum
  after,e:=modeRead();if e!=nil{return e}
  if after!=m{return fmt.Errorf("MMC2 mode changed during benchmark")}
  m.Verified=true
  r.Speeds=append(r.Speeds,Speed{Hz:hz,Width:width,Bytes:n,Elapsed:t,Sum:x.sum,FirstCRC:crc,HighSpeed:hs,Mode:m})
  return nil
 }
 stopped:=func()bool{return r.ExtraFailure!=nil}
 clock:=uint32(400000)
 set:=func(hz uint32)error{if clock==hz{return nil};if e:=changeClock(hz);e!=nil{return e};clock=hz;return nil}
 // Baseline and both SD bus widths at native oscillator rates; include exact
 // 25 MHz default speed only when CSD and a locked PLL permit it.
 widths:=[]uint32{1}
 if r.Details.Width4(){widths=append(widths,4)}
 for _,width:=range widths{
  if e=set(400000);e!=nil{return e}
  if width==4{if _,_,e=exec("bus width",2,0,0);e!=nil||stopped(){return e}}
  for _,hz:=range []uint32{400000,12000000,24000000,25000000}{
   if hz!=400000&&(r.TransferHz()<hz||hz==25000000&&!pllReady){continue}
   if e=set(hz);e!=nil{return e}
   n:=uint32(1024*1024);if hz==400000{n=128*1024}
   if e=benchmark(hz,width,n,false);e!=nil||stopped(){return e}
  }
 }
 // CMD6 switch-function is distinct from ACMD6 bus-width selection.
 // Do not request 1.8 V, SDR50/104, DDR50, UHS or any write/erase command.
 if Bits(r.CSD[:],95,84)&(1<<10)==0||Bits(r.Details.SCR[:],59,56)<1{
  r.HighSpeedStatus="no-cmd6";return nil
 }
 if e=set(400000);e!=nil{return e}
 x,_,e=exec("CMD6 check",3,0,0);if e!=nil||stopped(){return e}
 r.SwitchCheck,r.SwitchCheckValid=x.switchStatus,true
 if x.switchStatus[13]&2==0{r.HighSpeedStatus="unsupported";return nil}
 // Version >= 1 includes group 1 busy bits in bytes 28/29.
 if x.switchStatus[17]>=1&&x.switchStatus[29]&2!=0{r.HighSpeedStatus="busy";return nil}
 x,_,e=exec("CMD6 switch",4,0,0);if e!=nil||stopped(){return e}
 r.SwitchResult,r.SwitchResultValid=x.switchStatus,true
 if x.switchStatus[16]&15!=1{r.HighSpeedStatus="not-selected";return nil}
 r.HighSpeedStatus="selected"
 // Switch at low clock and test each supported width. No overclocking:
 // High Speed SDR maximum 50 MHz and all values are read back.
 for i:=len(widths)-1;i>=0;i--{
  width:=widths[i]
  if e=set(400000);e!=nil{return e}
  if width==1&&len(widths)==2{if _,_,e=exec("bus width",5,0,0);e!=nil||stopped(){return e}}
  for _,hz:=range []uint32{12000000,24000000,25000000,50000000}{
   if hz>=25000000&&!pllReady{continue}
   if e=set(hz);e!=nil{return e}
   if e=benchmark(hz,width,1024*1024,true);e!=nil||stopped(){return e}
  }
 }
 return nil
}
