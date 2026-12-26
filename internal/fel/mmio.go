package fel

import (
 "bytes"
 "encoding/binary"
 "fmt"
 "io"
)

// A33's established FEL scratch-code address (see sunxi-tools soc_info.c).
// The reported BootROM scratchpad at 0x7e00 is NOT the helper location.
const scratchAddress uint32 = 0x1000
const scratchSize = 64
const paramOffset = 40

// Original ARMv7-A single-word helper. See mmio-arm.md for the assembly.
// Running LDR/STR on the CPU avoids byte-oriented MMIO accesses.
var wordHelper = [...]uint32{
 0xe28f0020, // adr r0, params
 0xe5901000, // ldr r1, [r0]
 0xe5902004, // ldr r2, [r0, #4]
 0xe3520000, // cmp r2, #0
 0x05913000, // ldreq r3, [r1]
 0x05803008, // streq r3, [r0, #8]
 0x15903008, // ldrne r3, [r0, #8]
 0x15813000, // strne r3, [r1]
 0xf57ff04f, // dsb sy
 0xe12fff1e, // bx lr
}

func request(rw io.ReadWriter, command,address,length uint32)(bool,error){
 b:=make([]byte,16)
 binary.LittleEndian.PutUint32(b,command)
 binary.LittleEndian.PutUint32(b[4:],address)
 binary.LittleEndian.PutUint32(b[8:],length)
 if e:=writeAll(rw,header(16,0x12));e!=nil{return false,e}
 if e:=writeAll(rw,b);e!=nil{return false,e}
 return true,ack(rw)
}
func readStatus(rw io.ReadWriter)error{
 b,e:=receive(rw,8);if e!=nil{return e}
 if binary.LittleEndian.Uint32(b)!=0xffff||binary.LittleEndian.Uint32(b[4:])!=0{return fmt.Errorf("unexpected FEL status: %x",b)}
 return nil
}
func readMemory(rw io.ReadWriter,address,length uint32)([]byte,error){
 if _,e:=request(rw,0x103,address,length);e!=nil{return nil,e}
 b,e:=receive(rw,length);if e!=nil{return nil,e}
 return b,readStatus(rw)
}
func writeMemory(rw io.ReadWriter,address uint32,b []byte)error{
 if _,e:=request(rw,0x101,address,uint32(len(b)));e!=nil{return e}
 if e:=writeAll(rw,header(uint32(len(b)),0x12));e!=nil{return e}
 if e:=writeAll(rw,b);e!=nil{return e}
 if e:=ack(rw);e!=nil{return e}
 return readStatus(rw)
}
func execute(rw io.ReadWriter,address uint32)(bool,error){
 sent,e:=request(rw,0x102,address,0)
 if e!=nil{return sent,e}
 return true,readStatus(rw)
}

// MMIO owns a single freshly checked FEL transport. It never uses DRAM or SD.
// Restore SRAM on a healthy session; do not send further commands after a
// broken transaction or after dispatching a shutdown/reset.
type MMIO struct{
 rw io.ReadWriter
 saved []byte
 failed,terminal,closed bool
}

func NewMMIO(rw io.ReadWriter,v Version)(*MMIO,error){
 if !v.Supported(){return nil,fmt.Errorf("unsupported SoC or FEL protocol")}
 old,e:=readMemory(rw,scratchAddress,scratchSize)
 if e!=nil{return nil,fmt.Errorf("SRAM backup: %w",e)}
 m:=&MMIO{rw:rw,saved:old}
 image:=make([]byte,scratchSize)
 for i,w:=range wordHelper{binary.LittleEndian.PutUint32(image[i*4:],w)}
 if e=writeMemory(rw,scratchAddress,image);e!=nil{return nil,fmt.Errorf("SRAM helper upload: %w",e)}
 got,e:=readMemory(rw,scratchAddress,scratchSize)
 if e!=nil{return nil,fmt.Errorf("SRAM helper verification: %w",e)}
 if !bytes.Equal(got,image){
  // The protocol transaction is complete, but never execute mismatched code.
  if restoreErr:=m.Close();restoreErr!=nil{return nil,fmt.Errorf("SRAM verification mismatch; restore: %w",restoreErr)}
  return nil,fmt.Errorf("SRAM helper verification mismatch")
 }
 return m,nil
}
func(m *MMIO) usable(address uint32)error{
 if m.closed||m.failed||m.terminal{return fmt.Errorf("FEL MMIO session unavailable")}
 if address&3!=0{return fmt.Errorf("unaligned MMIO address 0x%08x",address)}
 return nil
}
func(m *MMIO) prepare(address,mode,value uint32)error{
 if e:=m.usable(address);e!=nil{return e}
 b:=make([]byte,12)
 binary.LittleEndian.PutUint32(b,address)
 binary.LittleEndian.PutUint32(b[4:],mode)
 binary.LittleEndian.PutUint32(b[8:],value)
 if e:=writeMemory(m.rw,scratchAddress+paramOffset,b);e!=nil{m.failed=true;return fmt.Errorf("MMIO parameters: %w",e)}
 return nil
}
func(m *MMIO) Read32(address uint32)(uint32,error){
 if e:=m.prepare(address,0,0);e!=nil{return 0,e}
 if _,e:=execute(m.rw,scratchAddress);e!=nil{m.failed=true;return 0,fmt.Errorf("MMIO read 0x%08x: %w",address,e)}
 b,e:=readMemory(m.rw,scratchAddress+paramOffset+8,4)
 if e!=nil{m.failed=true;return 0,e}
 return binary.LittleEndian.Uint32(b),nil
}
func(m *MMIO) Write32(address,value uint32)error{
 if e:=m.prepare(address,1,value);e!=nil{return e}
 if _,e:=execute(m.rw,scratchAddress);e!=nil{m.failed=true;return fmt.Errorf("MMIO write 0x%08x: %w",address,e)}
 return nil
}
// WriteFinal32 is used ONLY to explicitly power off or reset. A missing
// acknowledgement is possible if USB disappears; it is never retried.
func(m *MMIO) WriteFinal32(address,value uint32)(bool,error){
 if e:=m.prepare(address,1,value);e!=nil{return false,e}
 sent,e:=execute(m.rw,scratchAddress)
 m.terminal=sent
 if e!=nil{m.failed=true}
 return sent,e
}
func(m *MMIO) Close()error{
 if m.closed{return nil};m.closed=true
 if m.terminal{return nil}
 if m.failed{return fmt.Errorf("FEL transaction interrupted; no further writes attempted; reconnect device")}
 if e:=writeMemory(m.rw,scratchAddress,m.saved);e!=nil{return fmt.Errorf("SRAM restore: %w",e)}
 b,e:=readMemory(m.rw,scratchAddress,scratchSize)
 if e!=nil{return fmt.Errorf("SRAM restore verification: %w",e)}
 if !bytes.Equal(b,m.saved){return fmt.Errorf("SRAM restore verification mismatch")}
 return nil
}
