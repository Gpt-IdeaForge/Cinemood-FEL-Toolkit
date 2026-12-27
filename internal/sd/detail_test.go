package sd

import (
 "encoding/binary"
 "fmt"
 "hash/crc32"
 "testing"
 "time"
)
func TestBootHeaderChecksum(t *testing.T){
 data:=make([]byte,512)
 copy(data[4:12],"eGON.BT0")
 binary.LittleEndian.PutUint32(data[16:],512)
 binary.LittleEndian.PutUint32(data[12:],bootStamp)
 var sum uint32
 for i:=0;i<512;i+=4{sum+=binary.LittleEndian.Uint32(data[i:])}
 binary.LittleEndian.PutUint32(data[12:],sum)
 b:=bootHeader(data)
 if !b.eligible(128*1024*1024){t.Fatal("valid boot header rejected")}
 b.verify(sum-bootStamp+sum)
 if !b.Checked||!b.Valid||b.Calculated!=sum{t.Fatalf("%+v",b)}
 b.verify(sum-bootStamp+sum+1)
 if b.Valid{t.Fatal("corrupt sum accepted")}
 for _,n:=range []uint32{0,31,33,maxBootBytes+4}{b.Length=n;if b.eligible(1<<32){t.Fatalf("invalid length %d",n)}}
}
func TestCardFields(t *testing.T){
 r:=Result{CID:[16]byte{0xab,'X','Y','T','E','S','T','1',0x23,0x12,0x34,0x56,0x78,0x01,0xa7,0},CSD:[16]byte{0x40,0,0,0x32}}
 if r.Product()!="TEST1"||r.OEM()!="XY"||r.CardSerial()!=0x12345678||r.TransferHz()!=25000000{t.Fatalf("incorrect decoded card: %+v",r)}
 y,m:=r.CardDate();if y!=2026||m!=7{t.Fatalf("date %d-%d",y,m)}
 d:=CardDetails{SCRValid:true,SCR:[8]byte{2,5}}
 if !d.Width4()||Bits(d.SCR[:],51,48)!=5{t.Fatal("SCR decode")}
}
type extMock struct{
 calls [][4]uint32
 failAt int
 fast,corrupt,noHS,busyHS,rejectHS,badMode,mismatch bool
 hz,width uint32
}
func(m *extMock)clock(hz uint32)error{m.hz=hz;return nil}
func(m *extMock)readMode()(BusMode,error){
 hz,width:=m.hz,m.width
 if hz==0{hz=400000};if width==0{width=1}
 if m.badMode{width=8}
 return BusMode{Hz:hz,Width:width},nil
}
func(m *extMock)RunSDExtra(code []byte,mode,rca,lba,length uint32)([]byte,time.Duration,error){
 if len(code)==0||rca!=0x13880000{return nil,0,fmt.Errorf("unexpected config")}
 m.calls=append(m.calls,[4]uint32{mode,rca,lba,length})
 b:=make([]byte,0x700)
 set:=func(off int,v uint32){binary.LittleEndian.PutUint32(b[off:],v)}
 set(0,magic)
 if m.failAt==len(m.calls){set(4,11);set(8,17);return b,time.Second,nil}
 switch mode{
 case 0:set(36,7);set(32,0x900);b[0x100]=2;b[0x101]=5
 case 1:set(12,(length+511)/512);set(24,512);sum:=uint32(0x12345678);if m.mismatch&&m.hz==24000000{sum++};set(28,sum);b[0x300]=0x55;if m.corrupt{b[0x300]^=1}
 case 2:set(36,8);m.width=4
 case 5:set(36,8);m.width=1
 case 3,4:
  set(36,16);set(24,64)
  if !m.noHS{b[0x180+13]=2}
  if m.busyHS{b[0x180+17]=1;b[0x180+29]=2}
  if mode==4&&!m.rejectHS{b[0x180+16]=1}
 }
 if m.fast{return b,2*time.Millisecond,nil}
 return b,3*time.Second,nil
}
func TestExtendOrderAndStopOnFailure(t *testing.T){
 r:=benchmarkMockResult()
 m:=&extMock{}
 if e:=extend(&r,m,m.clock,m.readMode,true);e!=nil{t.Fatal(e)}
 if len(r.Speeds)!=16||r.Speeds[0].Width!=1||r.HighSpeedStatus!="selected"||r.SpeedMismatch{t.Fatalf("%+v %v",r,m.calls)}
 for _,w:=range []uint32{1,4}{
  for _,hz:=range []uint32{400000,12000000,24000000,25000000,50000000}{
   found:=false
   for _,s:=range r.Speeds{if s.Hz==hz&&s.Width==w&&s.HighSpeed==(hz==50000000)&&s.Mode.Verified{found=true}}
   if !found{t.Fatalf("missing %d/%d",hz,w)}
  }
 }
 r=benchmarkMockResult()
 m=&extMock{failAt:2}
 if e:=extend(&r,m,func(uint32)error{t.Fatal("changed clock after failure");return nil},m.readMode,true);e!=nil{t.Fatal(e)}
 if r.ExtraFailure==nil||r.ExtraFailure.Status!=11||len(m.calls)!=2||len(r.Speeds)!=0{t.Fatalf("failed to stop: %+v",r)}
}
func TestHighSpeedGating(t *testing.T){
 for _,c:=range []struct{m *extMock; pll bool; wantStatus string; wantCount int}{
  {&extMock{noHS:true},true,"unsupported",8},
  {&extMock{busyHS:true},true,"busy",8},
  {&extMock{rejectHS:true},true,"not-selected",8},
  {&extMock{},false,"selected",10},
 }{
  r:=benchmarkMockResult()
  if e:=extend(&r,c.m,c.m.clock,c.m.readMode,c.pll);e!=nil{t.Fatal(e)}
  if len(r.Speeds)!=c.wantCount||r.HighSpeedStatus!=c.wantStatus{t.Fatalf("%+v",r)}
  for _,s:=range r.Speeds{if s.Hz==50000000||!c.pll&&s.Hz>=25000000{t.Fatal("unsafe clock")}}
  if c.wantStatus=="unsupported"||c.wantStatus=="busy"{for _,call:=range c.m.calls{if call[0]==4{t.Fatal("unconfirmed switch")}}}
 }
}
func benchmarkMockResult()Result{
 b:=make([]byte,512);b[0]=0x55
 return Result{RCA:0x13880520,Capacity:128*1024*1024*1024,CSD:[16]byte{0x40,0,0,0x32,0x40},Sectors:[]Sector{{LBA:0,CRC32:crc32.ChecksumIEEE(b)}}}
}
func TestRejectImpossibleSpeedOrChangedData(t *testing.T){
 for _,c:=range []struct{hz,width,n uint32; elapsed time.Duration}{{400000,1,128*1024,2*time.Millisecond},{12000000,4,1024*1024,2*time.Millisecond},{24000000,4,1024*1024,2*time.Millisecond}}{
  if checkSpeedTiming(c.hz,c.width,c.n,c.elapsed)==nil{t.Fatalf("impossible benchmark accepted: %+v",c)}
 }
 if e:=checkSpeedTiming(400000,1,128*1024,3*time.Second);e!=nil{t.Fatal(e)}
 if e:=checkSpeedTiming(24000000,4,1024*1024,150*time.Millisecond);e!=nil{t.Fatal(e)}
 for _,m:=range []*extMock{{fast:true},{corrupt:true},{badMode:true}}{
  r:=benchmarkMockResult()
  if e:=extend(&r,m,func(uint32)error{t.Fatal("changed clock after rejected result");return nil},m.readMode,true);e==nil||len(r.Speeds)!=0{t.Fatalf("accepted invalid test: %+v",r)}
 }
}

func TestModeChecksumMismatchStops(t *testing.T){
 r:=benchmarkMockResult()
 m:=&extMock{mismatch:true}
 if e:=extend(&r,m,m.clock,m.readMode,true);e==nil||!r.SpeedMismatch||len(r.Speeds)!=2{t.Fatalf("%+v %v",r,e)}
}
