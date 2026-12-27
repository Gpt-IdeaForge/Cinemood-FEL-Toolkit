package sd

import (
 "encoding/binary"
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
type fakeBus struct{regs map[uint32]uint32;writes int;ran bool}
func(b *fakeBus)Read32(a uint32)(uint32,error){return b.regs[a],nil}
func(b *fakeBus)Write32(a,v uint32)error{
 b.writes++;b.regs[a]=v
 if a==base||a==base+0x18{b.regs[a]=0}
 return nil
}
func(b *fakeBus)RunSDProbe([]byte)([]byte,error){b.ran=true;return resultImage(),nil}
func TestControllerRestore(t *testing.T){
 b:=&fakeBus{regs:map[uint32]uint32{fields[0].addr:0x77777777,fields[1].addr:0x77777777}}
 if r,e:=Probe(b);e!=nil||len(r.Sectors)!=3||!b.ran{t.Fatalf("%+v %v",r,e)}
 for i,f:=range fields{want:=uint32(0);if i<2{want=0x77777777};if b.regs[f.addr]!=want{t.Fatalf("register %x not restored",f.addr)}}
}
func TestActiveControllerRejected(t *testing.T){
 b:=&fakeBus{regs:map[uint32]uint32{fields[4].addr:gateBit}}
 if _,e:=Probe(b);e==nil||b.writes!=0||b.ran{t.Fatal("active controller modified")}
}

func TestMassStorageHandoffRestoreOnlyBeforeDispatch(t *testing.T){
 for _,sent:=range []bool{false,true}{
  b:=&fakeBus{regs:map[uint32]uint32{fields[0].addr:0x77777777,fields[1].addr:0x77777777}}
  called:=false
  _,e:=Handoff(b,false,func(r Result)(bool,error){called=true;if len(r.Sectors)!=3||r.Capacity==0{t.Fatal("card not verified")};return sent,nil})
  if e!=nil||!called{t.Fatalf("handoff: %v",e)}
  if sent&&(b.regs[fields[4].addr]&gateBit==0||b.regs[fields[6].addr]==0){t.Fatal("SD clock restored after terminal launch")}
  if !sent&&(b.regs[fields[4].addr]&gateBit!=0||b.regs[fields[6].addr]!=0){t.Fatal("SD clock not restored before dispatch")}
 }
}

func TestDecodeMMCMode(t *testing.T){
 for _,c:=range []struct{ccu,wide,hz,width uint32}{{0x8002000e,0,400000,1},{0x80000001,0,12000000,1},{0x80000000,1,24000000,4}}{
  r:=decodeMode(c.ccu,0x10000,c.wide);if r.Hz!=c.hz||r.Width!=c.width{t.Fatalf("%+v => %+v",c,r)}
 }
 if decodeMode(0,0x10000,0).Hz!=0||decodeMode(0x80000000,0,0).Hz!=0{t.Fatal("disabled clock detected as enabled")}
}

func TestPLLClockDecode(t *testing.T){
 pll:=uint32(0x90041811)
 if pllRate(pll)!=600000000{t.Fatal("wrong PLL calculation")}
 for _,c:=range []struct{ccu,hz uint32}{{0x8151000b,25000000},{0x8140030b,50000000}}{
  r:=decodeModePLL(c.ccu,0x10000,1,pll)
  if r.Hz!=c.hz||r.Width!=4||r.PLL!=pll{t.Fatalf("%+v",r)}
  for _,bad:=range []uint32{pll&^pllEnable,pll&^pllLock,pll|(1<<25)}{if decodeModePLL(c.ccu,0x10000,1,bad).Hz!=0{t.Fatal("unusable PLL accepted")}}
 }
}
