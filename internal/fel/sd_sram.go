package fel

import (
 "bytes"
 "fmt"
 "encoding/binary"
 "time"
)

// RunSDProbe stages only the bounded A33 SD diagnostic helper in SRAM.
// A failed transport/execute or unconfirmed completion poisons the session.
// The scratch area used by the word helper is disjoint from this region.
func(m *MMIO) RunSDProbe(code []byte)([]byte,error){
 result,_,err:=m.runSDHelper(code,nil)
 return result,err
}

// RunSDExtra uses the same verified SRAM range, with a limited config record
// and measures EXECUTE through the confirmed completion read (not upload/restore).
func(m *MMIO) RunSDExtra(code []byte,mode,rca,lba,length uint32)([]byte,time.Duration,error){
 if mode>2||rca==0||rca&0xffff!=0||mode==1&&(length==0||length>0x200000||length&3!=0||uint64(lba)+(uint64(length)+511)/512>1<<32){
  return nil,0,fmt.Errorf("invalid SD diagnostic parameters")
 }
 config:=make([]byte,16)
 for i,v:=range []uint32{mode,rca,lba,length}{binary.LittleEndian.PutUint32(config[i*4:],v)}
 return m.runSDHelper(code,config)
}
func(m *MMIO) runSDHelper(code,config []byte)(result []byte,elapsed time.Duration,err error){
 const address uint32=0x2000
 const offset=0x600
 const size=0xd00
 if e:=m.usable(address);e!=nil{return nil,0,e}
 if len(code)==0||len(code)>offset||len(code)%4!=0{return nil,0,fmt.Errorf("invalid SD helper size")}
 old,e:=readMemory(m.rw,address,size)
 if e!=nil{m.failed=true;return nil,0,e}
 image:=make([]byte,size)
 copy(image,code)
 copy(image[offset+0xc0:],config)
 defer func(){
  if m.failed{return}
  e:=writeMemory(m.rw,address,old)
  if e==nil{
   var b []byte
   b,e=readMemory(m.rw,address,size)
   if e==nil&&!bytes.Equal(b,old){e=fmt.Errorf("SD SRAM restore mismatch")}
  }
  if e!=nil{m.failed=true;err=fmt.Errorf("SD SRAM restore: %w (previous: %v)",e,err)}
 }()
 if e=writeMemory(m.rw,address,image);e!=nil{m.failed=true;return nil,0,e}
 got,e:=readMemory(m.rw,address,size)
 if e!=nil{m.failed=true;return nil,0,e}
 if !bytes.Equal(got,image){return nil,0,fmt.Errorf("SD helper verification mismatch")}
 start:=time.Now()
 if _,e=execute(m.rw,address);e!=nil{m.failed=true;return nil,0,fmt.Errorf("SD helper execution: %w",e)}
 result,e=readMemory(m.rw,address+offset,size-offset)
 if e!=nil{m.failed=true;return nil,0,e}
 if len(result)<4||!bytes.Equal(result[:4],[]byte{0x33,0x52,0x44,0x53}){
  m.failed=true;return nil,0,fmt.Errorf("SD helper completion not confirmed; reconnect device")
 }
 // BootROM acknowledges EXEC before the ARM helper finishes. The next
 // memory read returns the verified completion record only after execution.
 elapsed=time.Since(start)
 return result,elapsed,nil
}

// RunSDIDMA uses only the verified SRAM window and a fixed, bounded DRAM
// workspace preflighted by PrepareDRAM. The helper owns MMC2 temporarily.
// A missing completion or unconfirmed DMA shutdown poisons the FEL session.
func(m *MMIO) RunSDIDMA(code []byte,rca,lastLBA uint32)([]byte,error){
 return m.runSDIDMA(code,rca,lastLBA,0)
}
// RunSDHandoff leaves a verified read-only card selected at 50 MHz on success.
func(m *MMIO) RunSDHandoff(code []byte,rca,lastLBA uint32)([]byte,error){
 return m.runSDIDMA(code,rca,lastLBA,1)
}
func(m *MMIO) runSDIDMA(code []byte,rca,lastLBA,mode uint32)(result []byte,err error){
 const address uint32=0x2000
 const config=0x2700
 const offset=0x2800
 const size=0x2a00
 if e:=m.usable(address);e!=nil{return nil,e}
 if len(code)<32||len(code)>config||rca==0||rca&0xffff!=0||lastLBA<32767{return nil,fmt.Errorf("invalid SD IDMA configuration")}
 old,e:=readMemory(m.rw,address,size);if e!=nil{m.failed=true;return nil,e}
 img:=make([]byte,size);copy(img,code)
 for i,v:=range []uint32{0x36474643,rca,lastLBA,mode}{binary.LittleEndian.PutUint32(img[config+i*4:],v)}
 defer func(){
  if m.failed{return}
  e:=writeMemory(m.rw,address,old)
  if e==nil{var got []byte;got,e=readMemory(m.rw,address,size);if e==nil&&!bytes.Equal(got,old){e=fmt.Errorf("SD IDMA SRAM restore mismatch")}}
  if e!=nil{m.failed=true;err=fmt.Errorf("SD IDMA restore: %w (previous: %v)",e,err)}
 }()
 if e=writeMemory(m.rw,address,img);e!=nil{m.failed=true;return nil,e}
 got,e:=readMemory(m.rw,address,size);if e!=nil{m.failed=true;return nil,e}
 if !bytes.Equal(got,img){return nil,fmt.Errorf("SD IDMA helper verification mismatch; not executed")}
 if _,e=execute(m.rw,address);e!=nil{m.failed=true;return nil,fmt.Errorf("SD IDMA execution uncertain: %w",e)}
 result,e=readMemory(m.rw,address+offset,size-offset);if e!=nil{m.failed=true;return nil,e}
 if len(result)!=0x200||binary.LittleEndian.Uint32(result)!=0x36414453{m.failed=true;return nil,fmt.Errorf("SD IDMA completion not confirmed; reconnect")}
 if binary.LittleEndian.Uint32(result[22*4:])!=1{m.failed=true;return result,fmt.Errorf("SD IDMA shutdown/card state unconfirmed; reconnect without further operations")}
 return result,nil
}
