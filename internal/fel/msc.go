package fel

import (
 "bytes"
 "encoding/binary"
 "fmt"
)

// LaunchMassStorage hands control to the terminal, read-only SRAM firmware.
// The image and config occupy only 0x2000..0x503b, below BootROM's protected
// stack region at 0x5c00. No execution is retried and no SRAM writes follow
// an uncertain/acknowledged terminal launch.
func(m *MMIO) LaunchMassStorage(code []byte,blocks uint32,serial string,restore [7]uint32)(sent bool,err error){
 const address uint32=0x2000
 const config=0x3000
 const size=0x303c
 if e:=m.usable(address);e!=nil{return false,e}
 if len(code)<32||len(code)>config||blocks==0||len(serial)!=19||serial[:3]!="CFT"{return false,fmt.Errorf("invalid mass-storage payload/config")}
 for _,c:=range serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return false,fmt.Errorf("invalid test serial")}}
 original,e:=readMemory(m.rw,address,size);if e!=nil{m.failed=true;return false,e}
 image:=make([]byte,size);copy(image,code)
 binary.LittleEndian.PutUint32(image[config:],0x4d534332)
 binary.LittleEndian.PutUint32(image[config+4:],blocks);copy(image[config+8:],serial)
 for i,v:=range restore{binary.LittleEndian.PutUint32(image[config+32+4*i:],v)}
 defer func(){
  if m.failed||m.terminal{return}
  e:=writeMemory(m.rw,address,original)
  if e==nil{
   var b []byte;b,e=readMemory(m.rw,address,size)
   if e==nil&&!bytes.Equal(b,original){e=fmt.Errorf("mass storage SRAM restore mismatch")}
  }
  if e!=nil{m.failed=true;err=fmt.Errorf("SRAM restore: %w",e)}
 }()
 if e=writeMemory(m.rw,address,image);e!=nil{m.failed=true;return false,e}
 got,e:=readMemory(m.rw,address,size);if e!=nil{m.failed=true;return false,e}
 if !bytes.Equal(got,image){return false,fmt.Errorf("mass storage SRAM verification mismatch")}
 sent,e=execute(m.rw,address)
 m.terminal=sent
 if e!=nil{m.failed=true;return sent,fmt.Errorf("terminal USB gadget launch: %w",e)}
 return sent,nil
}
