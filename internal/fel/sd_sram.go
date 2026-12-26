package fel

import (
 "bytes"
 "fmt"
)

// RunSDProbe stages only the bounded A33 SD diagnostic helper in SRAM.
// A failed transport/execute or unconfirmed completion poisons the session.
// The scratch area used by the word helper is disjoint from this region.
func(m *MMIO) RunSDProbe(code []byte)(result []byte,err error){
 const address uint32=0x2000
 const offset=0x600
 const size=0xd00
 if e:=m.usable(address);e!=nil{return nil,e}
 if len(code)==0||len(code)>offset||len(code)%4!=0{return nil,fmt.Errorf("invalid SD helper size")}
 old,e:=readMemory(m.rw,address,size)
 if e!=nil{m.failed=true;return nil,e}
 image:=make([]byte,size)
 copy(image,code)
 defer func(){
  if m.failed{return}
  e:=writeMemory(m.rw,address,old)
  if e==nil{
   var b []byte
   b,e=readMemory(m.rw,address,size)
   if e==nil&&!bytes.Equal(b,old){e=fmt.Errorf("SD SRAM restore mismatch")}
  }
  if e!=nil{m.failed=true;err=fmt.Errorf("SD SRAM restore: %w",e)}
 }()
 if e=writeMemory(m.rw,address,image);e!=nil{m.failed=true;return nil,e}
 got,e:=readMemory(m.rw,address,size)
 if e!=nil{m.failed=true;return nil,e}
 if !bytes.Equal(got,image){return nil,fmt.Errorf("SD helper verification mismatch")}
 if _,e=execute(m.rw,address);e!=nil{m.failed=true;return nil,fmt.Errorf("SD helper execution: %w",e)}
 result,e=readMemory(m.rw,address+offset,size-offset)
 if e!=nil{m.failed=true;return nil,e}
 if len(result)<4||!bytes.Equal(result[:4],[]byte{0x33,0x52,0x44,0x53}){
  m.failed=true;return nil,fmt.Errorf("SD helper completion not confirmed; reconnect device")
 }
 return result,nil
}
