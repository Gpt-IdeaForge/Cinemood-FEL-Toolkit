package sd

import (
 "encoding/binary"
 "fmt"
 "testing"
)
func resultImage()[]byte{
 b:=make([]byte,0x700)
 set:=func(off int,v uint32){binary.LittleEndian.PutUint32(b[off:],v)}
 set(0,magic);set(8,17);set(12,4);set(28,0xc0ff8000)
 set(88,0x40000000);set(84,3);set(80,0xffff0000)
 set(60,512);set(92,3)
 b[0x100+510]=0x55;b[0x100+511]=0xaa
 copy(b[0x300+4:],[]byte("eGON.BT0"))
 return b
}
func TestParseThreeSectors(t *testing.T){
 r,e:=parse(resultImage())
 if e!=nil||len(r.Sectors)!=3||r.Capacity!=128*1024*1024*1024||!r.Sectors[0].MBR||!r.Sectors[1].BootMagic||r.Sectors[2].LBA!=2048{t.Fatalf("%+v %v",r,e)}
}
func TestParsePartialAndInvalid(t *testing.T){
 b:=resultImage()
 binary.LittleEndian.PutUint32(b[4:],11)
 binary.LittleEndian.PutUint32(b[92:],1)
 binary.LittleEndian.PutUint32(b[60:],32)
 r,e:=parse(b);if e!=nil||len(r.Sectors)!=1||r.Received!=32{t.Fatalf("%+v %v",r,e)}
 binary.LittleEndian.PutUint32(b[92:],4)
 if _,e=parse(b);e==nil{t.Fatal("invalid count accepted")}
 if _,e=parse(b[:32]);e==nil{t.Fatal("truncated result accepted")}
}
type fakeBus struct{regs map[uint32]uint32;writes int;ran bool;image []byte;failRestore bool}
func(b *fakeBus)Read32(a uint32)(uint32,error){return b.regs[a],nil}
func(b *fakeBus)Write32(a,v uint32)error{
 if b.ran&&b.failRestore{return fmt.Errorf("restore failed")}
 b.writes++;b.regs[a]=v
 if a==base||a==base+0x18{b.regs[a]=0}
 return nil
}
func(b *fakeBus)RunSDProbe([]byte)([]byte,error){b.ran=true;if b.image!=nil{return b.image,nil};return resultImage(),nil}
func TestControllerRestore(t *testing.T){
 b:=&fakeBus{regs:map[uint32]uint32{fields[0].addr:0x77777777,fields[1].addr:0x77777777}}
 if r,e:=Probe(b);e!=nil||len(r.Sectors)!=3||!b.ran{t.Fatalf("%+v %v",r,e)}
 for i,f:=range fields{want:=uint32(0);if i<2{want=0x77777777};if b.regs[f.addr]!=want{t.Fatalf("register %x not restored",f.addr)}}
}
func TestActiveControllerRejected(t *testing.T){
 b:=&fakeBus{regs:map[uint32]uint32{fields[4].addr:gateBit}}
 if _,e:=Probe(b);e==nil||b.writes!=0||b.ran{t.Fatal("active controller modified")}
}

func TestNoCardFailureAndRestore(t *testing.T){
 image:=make([]byte,0x700)
 for off,v:=range map[int]uint32{0:magic,4:3,8:8,32:0x100}{binary.LittleEndian.PutUint32(image[off:],v)}
 for _,fail:=range []bool{false,true}{
  b:=&fakeBus{regs:map[uint32]uint32{fields[0].addr:0x77777777,fields[1].addr:0x77777777},image:image,failRestore:fail}
  _,e:=PrepareMSC(b,false)
  init,ok:=e.(*InitFailure)
  if fail{if e==nil||ok{t.Fatalf("failed restore treated as recoverable: %v",e)};continue}
  if !ok||!NoCardResponse(init.Command,init.Status,init.RINT){t.Fatalf("no card not classified: %v",e)}
  for i,f:=range fields{want:=uint32(0);if i<2{want=0x77777777};if b.regs[f.addr]!=want{t.Fatalf("register %x not restored",f.addr)}}
 }
 b:=&fakeBus{regs:map[uint32]uint32{fields[0].addr:0x77777777,fields[1].addr:0x77777777},image:image}
 if v,e:=Probe(b);e!=nil||!NoCardResponse(v.Command,v.Status,v.RINT){t.Fatalf("diagnostics should return card status without transport failure: %+v %v",v,e)}
 if NoCardResponse(17,3,0x100)||NoCardResponse(8,3,0x80)||NoCardResponse(8,0,0){t.Fatal("wrongly diagnosed no response")}
}

func TestWriteProtectedMSCBeforeHandoff(t *testing.T){
 for _,fail:=range []bool{false,true}{
  image:=resultImage()
  binary.LittleEndian.PutUint32(image[48:],0x13880000)
  binary.LittleEndian.PutUint32(image[76:],0x2000)
  b:=&fakeBus{regs:map[uint32]uint32{fields[0].addr:0x77777777,fields[1].addr:0x77777777},image:image,failRestore:fail}
  _,e:=PrepareMSC(b,true)
  if e==nil||RecoverableMSCError(e)==fail{t.Fatalf("write protection/restore classification: %v",e)}
  if !fail{
   if _,ok:=e.(*CardRejected);!ok{t.Fatalf("expected card rejection: %v",e)}
   for i,f:=range fields{want:=uint32(0);if i<2{want=0x77777777};if b.regs[f.addr]!=want{t.Fatalf("register %x not restored",f.addr)}}
  }
 }
}
