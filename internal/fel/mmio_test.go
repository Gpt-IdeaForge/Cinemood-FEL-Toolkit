package fel

import (
 "bytes"
 "encoding/binary"
 "testing"
 "time"
)

func ackBytes()[]byte{return unhex("41575553000000000000000000")}
func statusBytes()[]byte{return unhex("ffff000000000000")}
func readReply(b []byte)[]byte{return bytes.Join([][]byte{ackBytes(),b,ackBytes(),statusBytes(),ackBytes()},nil)}
func writeReply()[]byte{return bytes.Join([][]byte{ackBytes(),ackBytes(),statusBytes(),ackBytes()},nil)}
func exeReply()[]byte{return bytes.Join([][]byte{ackBytes(),statusBytes(),ackBytes()},nil)}
func helperImage()[]byte{b:=make([]byte,scratchSize);for i,w:=range wordHelper{binary.LittleEndian.PutUint32(b[i*4:],w)};return b}
func initReply(old []byte)[]byte{return bytes.Join([][]byte{readReply(old),writeReply(),readReply(helperImage())},nil)}
func reqBytes(cmd,address,length uint32)[]byte{
 b:=make([]byte,16);binary.LittleEndian.PutUint32(b,cmd);binary.LittleEndian.PutUint32(b[4:],address);binary.LittleEndian.PutUint32(b[8:],length)
 return append(header(16,0x12),b...)
}
func TestWordSessionAndRestore(t *testing.T){
 old:=bytes.Repeat([]byte{0x42},scratchSize)
 input:=bytes.Join([][]byte{initReply(old),writeReply(),exeReply(),readReply(unhex("78563412")),writeReply(),exeReply(),writeReply(),readReply(old)},nil)
 m:=&mock{input:bytes.NewReader(input)}
 s,e:=NewMMIO(m,Version{SoC:A33,Protocol:1});if e!=nil{t.Fatal(e)}
 v,e:=s.Read32(0x01f0340c);if e!=nil||v!=0x12345678{t.Fatalf("%08x %v",v,e)}
 if e=s.Write32(0x01f03404,0x050b);e!=nil{t.Fatal(e)}
 if e=s.Close();e!=nil{t.Fatal(e)}
 out:=m.output.Bytes()
 for _,want:=range [][]byte{
  reqBytes(0x103,0x1000,64),reqBytes(0x101,0x1000,64),reqBytes(0x101,0x1028,12),reqBytes(0x102,0x1000,0),reqBytes(0x103,0x1030,4),
  unhex("0c34f0010000000000000000"),unhex("0434f001010000000b050000"),old,
 }{if !bytes.Contains(out,want){t.Fatalf("missing request %x",want)}}
 if m.input.Len()!=0{t.Fatal("unconsumed response")}
}
func TestFinalCommandNoRestoreOrRetry(t *testing.T){
 old:=make([]byte,scratchSize)
 // Execution request itself is dispatched, but the expected disconnect
 // means no acknowledgement arrives.
 m:=&mock{input:bytes.NewReader(append(initReply(old),writeReply()...))}
 s,e:=NewMMIO(m,Version{SoC:A33,Protocol:1});if e!=nil{t.Fatal(e)}
 sent,e:=s.WriteFinal32(0x01c20cb8,1);if !sent||e==nil{t.Fatalf("%v %v",sent,e)}
 n:=m.output.Len()
 if e=s.Close();e!=nil{t.Fatal(e)}
 if _,e=s.WriteFinal32(0x01c20cb8,1);e==nil{t.Fatal("terminal session accepted second write")}
 if n!=m.output.Len(){t.Fatal("a command was repeated after disconnect")}
}
func TestBadHelperNeverExecuted(t *testing.T){
 old:=make([]byte,scratchSize);bad:=helperImage();bad[0]^=1
 input:=bytes.Join([][]byte{readReply(old),writeReply(),readReply(bad),writeReply(),readReply(old)},nil)
 m:=&mock{input:bytes.NewReader(input)}
 if _,e:=NewMMIO(m,Version{SoC:A33,Protocol:1});e==nil{t.Fatal("accepted corrupt helper")}
 if bytes.Contains(m.output.Bytes(),reqBytes(0x102,0x1000,0)){t.Fatal("executed corrupt helper")}
}
func TestWrongChipNoAccess(t *testing.T){
 m:=&mock{input:bytes.NewReader(nil)}
 if _,e:=NewMMIO(m,Version{SoC:0x1680,Protocol:1});e==nil||m.output.Len()!=0{t.Fatal("unexpected MMIO access")}
}

func TestSDHelperScopedBackup(t *testing.T){
 old:=bytes.Repeat([]byte{0x42},0xd00)
 code:=[]byte{1,2,3,4}
 image:=make([]byte,0xd00);copy(image,code)
 result:=make([]byte,0x700);copy(result,[]byte{0x33,0x52,0x44,0x53})
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image),exeReply(),readReply(result),writeReply(),readReply(old)},nil))}
 s:=&MMIO{rw:m}
 got,e:=s.RunSDProbe(code);if e!=nil||!bytes.Equal(got,result)||m.input.Len()!=0{t.Fatalf("SD execution failed: %v",e)}
 if !bytes.Contains(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("missing SD execution")}
}
func TestSDHelperUnconfirmedDoesNotRestore(t *testing.T){
 code:=[]byte{1,2,3,4}
 old:=make([]byte,0xd00);image:=make([]byte,0xd00);copy(image,code)
 result:=make([]byte,0x700)
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image),exeReply(),readReply(result)},nil))}
 s:=&MMIO{rw:m}
 if _,e:=s.RunSDProbe(code);e==nil||!s.failed{t.Fatal("unconfirmed execution accepted")}
 n:=m.output.Len()
 if e:=s.Close();e==nil||n!=m.output.Len(){t.Fatal("attempted restoration after unconfirmed execution")}
}

func TestSDExtraParametersAndScopedRestore(t *testing.T){
 old:=bytes.Repeat([]byte{0x42},0xd00)
 code:=[]byte{1,2,3,4}
 image:=make([]byte,0xd00);copy(image,code)
 for i,v:=range []uint32{1,0x13880000,2048,1024}{binary.LittleEndian.PutUint32(image[0x6c0+4*i:],v)}
 result:=make([]byte,0x700);copy(result,[]byte{0x33,0x52,0x44,0x53})
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image),exeReply(),readReply(result),writeReply(),readReply(old)},nil))}
 s:=&MMIO{rw:m}
 if got,elapsed,e:=s.RunSDExtra(code,1,0x13880000,2048,1024);e!=nil||elapsed<0||!bytes.Equal(got,result)||m.input.Len()!=0{t.Fatalf("SD extra execution: %v",e)}
 n:=m.output.Len()
 if _,_,e:=s.RunSDExtra(code,1,0x13880000,0xffffffff,1024);e==nil||n!=m.output.Len(){t.Fatal("overflowing read accepted")}
}

// Simulate BootROM acknowledging EXEC immediately but blocking the next
// response while the ARM helper runs. Only completion-inclusive timing works.
type delayedResultMock struct{
 *mock
 remaining int
 delayed bool
}
func(m *delayedResultMock)Read(b []byte)(int,error){
 if !m.delayed&&m.input.Len()<=m.remaining{
  m.delayed=true
  time.Sleep(30*time.Millisecond)
 }
 return m.mock.Read(b)
}
func TestSDTimingIncludesResultRead(t *testing.T){
 old:=make([]byte,0xd00)
 code:=[]byte{1,2,3,4}
 image:=make([]byte,0xd00);copy(image,code)
 for i,v:=range []uint32{1,0x13880000,0,512}{binary.LittleEndian.PutUint32(image[0x6c0+4*i:],v)}
 result:=make([]byte,0x700);copy(result,[]byte{0x33,0x52,0x44,0x53})
 tail:=bytes.Join([][]byte{readReply(result),writeReply(),readReply(old)},nil)
 input:=bytes.Join([][]byte{readReply(old),writeReply(),readReply(image),exeReply(),tail},nil)
 m:=&delayedResultMock{mock:&mock{input:bytes.NewReader(input)},remaining:len(tail)}
 s:=&MMIO{rw:m}
 _,elapsed,e:=s.RunSDExtra(code,1,0x13880000,0,512)
 if e!=nil||!m.delayed||elapsed<30*time.Millisecond{t.Fatalf("helper wait excluded: %v, %v",elapsed,e)}
}

func TestLaunchMassStorageTerminal(t *testing.T){
 code:=bytes.Repeat([]byte{0x42},64)
 old:=make([]byte,0x3060);image:=make([]byte,0x3060);copy(image,code)
 binary.LittleEndian.PutUint32(image[0x3000:],0x4d534333);binary.LittleEndian.PutUint32(image[0x3004:],4096)
 serial:="CFT0123456789ABCDEF";copy(image[0x3008:],serial)
 restore:=[7]uint32{1,2,3,4,5,6,7};for i,v:=range restore{binary.LittleEndian.PutUint32(image[0x3020+4*i:],v)}
 binary.LittleEndian.PutUint32(image[0x303c:],1)
 input:=bytes.Join([][]byte{readReply(old),writeReply(),readReply(image),exeReply()},nil)
 m:=&mock{input:bytes.NewReader(input)};s:=&MMIO{rw:m}
 sent,e:=s.LaunchMassStorage(code,4096,serial,restore,1)
 if !sent||e!=nil||!s.terminal||m.input.Len()!=0{t.Fatalf("terminal launch: %v %v",sent,e)}
 n:=m.output.Len()
 if e=s.Close();e!=nil||m.output.Len()!=n{t.Fatal("wrote SRAM after handoff")}
}

func TestMassStoragePreflightRestores(t *testing.T){
 code:=bytes.Repeat([]byte{0x42},64)
 old:=make([]byte,mscSize);image:=make([]byte,mscSize);copy(image,code)
 binary.LittleEndian.PutUint32(image[mscConfig:],mscMagic);binary.LittleEndian.PutUint32(image[mscConfig+4:],4096)
 serial:="CFT0123456789ABCDEF";copy(image[mscConfig+8:],serial)
 binary.LittleEndian.PutUint32(image[mscConfig+60:],5)
 result:=make([]byte,32)
 for i,v:=range []uint32{0x4d535450,0,0x1234,0x9876,0x5678,0xc,0x900,3}{binary.LittleEndian.PutUint32(result[i*4:],v)}
 input:=bytes.Join([][]byte{readReply(old),writeReply(),readReply(image),exeReply(),readReply(result),writeReply(),readReply(old)},nil)
 m:=&mock{input:bytes.NewReader(input)};s:=&MMIO{rw:m}
 r,e:=s.TestMassStorageRead(code,4096,serial,[7]uint32{},1)
 if e!=nil||s.terminal||s.failed||r.Blocks!=3||r.FirstCRC!=0x1234||r.SecondCRC!=0x9876||r.ThirdCRC!=0x5678||m.input.Len()!=0{t.Fatalf("preflight: %+v %v",r,e)}
}
