package fel

import (
 "bytes"
 "encoding/binary"
 "fmt"
)

const mscAddress uint32=0x2000
const mscConfig=0x3000
const mscSize=0x3060
const mscResult=0x3040
const mscMagic=0x4d534333

// MSCReadCheck reports the native CMD17/CMD18 preflight, before switching USB.
type MSCReadCheck struct{
 Status,FirstCRC,SingleCRC,MultiCRC,IRQ,R1,Blocks uint32
}

// Stage an identical verified image for either a bounded SRAM read test or
// the terminal USB gadget. No subsequent SRAM writes follow terminal dispatch.
func(m *MMIO) withMSCImage(code []byte,blocks uint32,serial string,restore [7]uint32,flags uint32,body func()error)(err error){
 if e:=m.usable(mscAddress);e!=nil{return e}
 if len(code)<32||len(code)>mscConfig||blocks==0||len(serial)!=19||serial[:3]!="CFT"||flags>7{return fmt.Errorf("invalid mass-storage payload/config")}
 for _,c:=range serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return fmt.Errorf("invalid test serial")}}
 original,e:=readMemory(m.rw,mscAddress,mscSize);if e!=nil{m.failed=true;return e}
 image:=make([]byte,mscSize);copy(image,code)
 binary.LittleEndian.PutUint32(image[mscConfig:],mscMagic)
 binary.LittleEndian.PutUint32(image[mscConfig+4:],blocks);copy(image[mscConfig+8:],serial)
 for i,v:=range restore{binary.LittleEndian.PutUint32(image[mscConfig+32+4*i:],v)}
 binary.LittleEndian.PutUint32(image[mscConfig+60:],flags)
 defer func(){
  if m.failed||m.terminal{return}
  e:=writeMemory(m.rw,mscAddress,original)
  if e==nil{
   var b []byte;b,e=readMemory(m.rw,mscAddress,mscSize)
   if e==nil&&!bytes.Equal(b,original){e=fmt.Errorf("mass storage SRAM restore mismatch")}
  }
  if e!=nil{m.failed=true;err=fmt.Errorf("SRAM restore: %w (previous result: %v)",e,err)}
 }()
 if e=writeMemory(m.rw,mscAddress,image);e!=nil{m.failed=true;return e}
 got,e:=readMemory(m.rw,mscAddress,mscSize);if e!=nil{m.failed=true;return e}
 if !bytes.Equal(got,image){return fmt.Errorf("mass storage SRAM verification mismatch")}
 return body()
}

// TestMassStorageRead executes the actual SD reader without touching USB.
// It restores SRAM after verified completion, even if the card read failed.
func(m *MMIO) TestMassStorageRead(code []byte,blocks uint32,serial string,restore [7]uint32,flags uint32)(out MSCReadCheck,err error){
 if flags>3||flags&2!=0&&blocks<8{return out,fmt.Errorf("invalid MSC test mode")}
 err=m.withMSCImage(code,blocks,serial,restore,flags|4,func()error{
  if _,e:=execute(m.rw,mscAddress);e!=nil{m.failed=true;return fmt.Errorf("MSC SD test execution: %w",e)}
  raw,e:=readMemory(m.rw,mscAddress+mscResult,32)
  if e!=nil{m.failed=true;return e}
  if len(raw)!=32||binary.LittleEndian.Uint32(raw)!=0x4d535450{m.failed=true;return fmt.Errorf("MSC SD test completion not confirmed")}
  w:=func(i int)uint32{return binary.LittleEndian.Uint32(raw[i*4:])}
  out=MSCReadCheck{w(1),w(2),w(3),w(4),w(5),w(6),w(7)}
  expected:=uint32(1);if flags&2!=0{expected=8}
  if out.Status>3||out.Blocks!=expected{return fmt.Errorf("invalid MSC SD test result")}
  return nil
 })
 return
}

// LaunchMassStorage hands control to the terminal, read-only SRAM firmware.
func(m *MMIO) LaunchMassStorage(code []byte,blocks uint32,serial string,restore [7]uint32,flags uint32)(sent bool,err error){
 if flags>3{return false,fmt.Errorf("invalid MSC mode")}
 err=m.withMSCImage(code,blocks,serial,restore,flags,func()error{
  var e error
  sent,e=execute(m.rw,mscAddress)
  m.terminal=sent
  if e!=nil{m.failed=true;return fmt.Errorf("terminal USB gadget launch: %w",e)}
  return nil
 })
 return
}
