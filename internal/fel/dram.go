package fel

import (
 "bytes"
 "crypto/sha256"
 "encoding/binary"
 "fmt"
 "io"
 "time"
)

type dramReg struct{addr,mask,value uint32}
var coldDRAM=[]dramReg{
 {0x01c20020,^uint32(0),3},{0x01c2004c,^uint32(0),0x1800},
 {0x01c20060,^uint32(0),0x01000040},{0x01c202c0,^uint32(0),0x01000040},
 {0x01c200f4,^uint32(0),1},{0x01c200f8,^uint32(0),0x30},
 {0x01c200fc,^uint32(0),0x80000000},{0x01c2015c,^uint32(0),0x81000002},
}
var warmDRAM=[]dramReg{
 {0x01c2004c,^uint32(0),0x91002d00},{0x01c200f4,^uint32(0),0x80000003},
 {0x01c20060,0x4000,0x4000},{0x01c202c0,0x4000,0x4000},
 {0x01c62000,^uint32(0),0x4318f4},{0x01c63018,^uint32(0),1},
 {0x01c63010,0x0ff00001,1},{0x01c62094,1,1},
}
var cpuProfile=[]dramReg{
 {0x01c20000,^uint32(0),0x90001300},{0x01c20028,^uint32(0),0x90041811},
 {0x01c20050,^uint32(0),0x20003},{0x01c20054,^uint32(0),0x2110},{0x01c2015c,^uint32(0),0x81000002},
}
func matchDRAM(m dramRegisters,profile []dramReg)(bool,error){
 for _,r:=range profile{v,e:=m.Read32(r.addr);if e!=nil{return false,e};if v&r.mask!=r.value{return false,nil}}
 return true,nil
}
// PrepareDRAM runs the exact tested initialization binary on the measured
// A33/1 GiB DDR3L board. Caller has validated PMIC and RTC before entry.
// This is not a generic Allwinner DRAM training algorithm.
// Physical DDR3L [0x40000000,0x80000000); the first 128 MiB contain
// reserved regions and MMU tables. Keep a further 32 MiB at the top.
const RAMBase uint32=0x48000000
const RAMEnd uint32=0x80000000
const RAMTopReserveMiB=32
const RAMMaxMiB=int((RAMEnd-RAMBase)>>20)-RAMTopReserveMiB
func RAMSizes()[]int{return []int{128,256,512,RAMMaxMiB}}
func RAMSizeOK(mib int)bool{return mib==128||mib==256||mib==512||mib==RAMMaxMiB}
func ramSampleAddresses(mib int)[]uint32{
 if !RAMSizeOK(mib){return nil}
 a:=[]uint32{0x47ffb000,0x47ffc000}
 for off:=0;off<mib;off+=128{
  base:=RAMBase+uint32(off)*1024*1024
  span:=min(128,mib-off)
  a=append(a,base,base+uint32(span)*1024*1024-4096)
 }
 return a
}
func PrepareDRAM(rw io.ReadWriter,v Version,code []byte,mib int)(string,error){
 if !RAMSizeOK(mib){return "",fmt.Errorf("invalid RAM disk size")}
 if !v.Supported()||v.Scratchpad!=0x7e00||len(code)!=1540||fmt.Sprintf("%x",sha256.Sum256(code))!="8620117b677535a4164ffef92d5aa8a35b9b2f9968a47385330295b99f5f6174"{return "",fmt.Errorf("unrecognized DRAM helper or unsupported A33")}
 m,e:=NewMMIO(rw,v);if e!=nil{return "",e}
 profile,cold,e:=prepareDRAMClocks(m,time.Sleep)
 closeErr:=m.Close()
 if e!=nil{if closeErr!=nil{return profile,fmt.Errorf("%v; FEL restore: %w",e,closeErr)};return profile,e}
 if closeErr!=nil{return profile,closeErr}
 mode:="DRAM already initialized"
 if cold{
  const start=0x2000
  old,e:=readMemory(rw,start,0x1100);if e!=nil{return profile,e}
  image:=make([]byte,0x1100);copy(image,code)
  if e=writeMemory(rw,start,image);e!=nil{return profile,e}
  got,e:=readMemory(rw,start,0x1100);if e!=nil{return profile,e}
  if !bytes.Equal(image,got){
   if e=writeMemory(rw,start,old);e!=nil{return profile,fmt.Errorf("DRAM helper readback mismatch; SRAM restore: %w",e)}
   restored,e:=readMemory(rw,start,0x1100);if e!=nil{return profile,fmt.Errorf("DRAM helper readback mismatch; SRAM restore verification: %w",e)}
   if !bytes.Equal(old,restored){return profile,fmt.Errorf("DRAM helper readback mismatch; SRAM restoration mismatch")}
   return profile,fmt.Errorf("DRAM helper readback mismatch; no execution; SRAM restored")
  }
  if _,e=execute(rw,start);e!=nil{return profile,fmt.Errorf("DRAM helper execution uncertain: %w",e)}
  raw,e:=readMemory(rw,0x3000,64);if e!=nil{return profile,e}
  if binary.LittleEndian.Uint32(raw)!=0x44524131||binary.LittleEndian.Uint32(raw[60:])!=0x444f4e45{return profile,fmt.Errorf("DRAM result marker missing; cold reset required")}
  if e=writeMemory(rw,start,old);e!=nil{return profile,e}
  got,e=readMemory(rw,start,0x1100);if e!=nil{return profile,e}
  if !bytes.Equal(old,got){return profile,fmt.Errorf("DRAM SRAM restoration mismatch")}
  if binary.LittleEndian.Uint32(raw[4:])!=0||binary.LittleEndian.Uint32(raw[8:])!=8{return profile,fmt.Errorf("DRAM training failed, status=%d stage=%d",binary.LittleEndian.Uint32(raw[4:]),binary.LittleEndian.Uint32(raw[8:]))}
  m,e=NewMMIO(rw,v);if e!=nil{return profile,e}
  warm,e:=matchDRAM(m,warmDRAM)
  closeErr:=m.Close()
  if e!=nil{if closeErr!=nil{return profile,fmt.Errorf("%v; FEL restore: %w",e,closeErr)};return profile,e}
  if closeErr!=nil{return profile,closeErr}
  if !warm{return profile,fmt.Errorf("DRAM training readback mismatch")}
  mode="DRAM initialized"
 }
 // Small independent patterns verify RAM, including table storage and both
 // boundaries of each 128 MiB span of the selected disk; never read/write SD.
 addrs:=ramSampleAddresses(mib)
 patterns:=make([][]byte,len(addrs))
 for i,a:=range addrs{
  p:=make([]byte,4096);for j:=0;j<len(p);j+=4{binary.LittleEndian.PutUint32(p[j:],a^uint32(j)*0x9e3779b9)}
  patterns[i]=p;if e=writeMemory(rw,a,p);e!=nil{return profile,e}
 }
 for i,a:=range addrs{p,e:=readMemory(rw,a,4096);if e!=nil{return profile,e};if !bytes.Equal(p,patterns[i]){return profile,fmt.Errorf("DRAM memory sample failed at %08X",a)}}
 return fmt.Sprintf("%s\r\n%s; %d MiB boundary/table checks passed",profile,mode,mib),nil
}
