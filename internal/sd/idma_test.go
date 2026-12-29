package sd

import (
 "encoding/binary"
 "testing"
)
func validIDMA()[]byte{
 b:=make([]byte,0x200);w:=func(i int,x uint32){binary.LittleEndian.PutUint32(b[i*4:],x)}
 w(0,0x36414453);w(2,9);w(3,18);w(4,0x400c);w(5,0x102);w(8,0x8130030b);w(9,1);w(10,0x90041811);w(11,1);w(12,8);w(13,3);w(14,16*1024*1024);w(15,18000000);w(16,19000000);w(18,42);w(21,42);w(22,1);w(23,1)
 b[96+13]=2;b[160+16]=1
 w(56+6*3,0x8130030b);w(58+6*3,0x400c);w(59+6*3,0x102)
 w(104,16*1024*1024);w(105,16*1024*1024);w(107,6);w(108,0x80000000);w(109,13);w(110,4);w(111,0x900)
 return b
}
func TestIDMAResult(t *testing.T){
 b:=validIDMA();r,e:=parseIDMA(b);if e!=nil||r.Rate(r.Ticks1)<22||r.Rate(r.Ticks1)>23{t.Fatalf("%+v %v",r,e)}
 for _,tc:=range []struct{i int;v uint32}{{15,1},{16,0},{22,0},{14,512},{12,0},{13,8},{23,7},{10,0},{3,25},{1,27},{104,15*1024*1024},{105,0},{106,2048},{107,5},{108,0x8130030b},{109,12},{110,0x44},{111,0xb00},{112,0x200},{56+6*4,0x8140030b}}{
  b=validIDMA();binary.LittleEndian.PutUint32(b[tc.i*4:],tc.v)
  if _,e=parseIDMA(b);e==nil{t.Fatalf("bad field %d accepted",tc.i)}
 }
}

func TestIDMAFailedPassAndCleanup(t *testing.T){
 b:=validIDMA();w:=func(i int,x uint32){binary.LittleEndian.PutUint32(b[i*4:],x)}
 w(1,26);w(2,7);w(4,0xa4);w(5,0);w(7,0x8000001a);w(14,0);w(15,0);w(16,0)
 w(104,2*1024*1024);w(105,0);w(106,4096)
 r,e:=parseIDMA(b);if e!=nil||r.Status!=26||r.Cleanup!=1||r.FailLBA!=4096||r.Tries!=1{t.Fatalf("%+v %v",r,e)}
 w(22,0);w(107,4);w(109,12);w(110,0x20)
 r,e=parseIDMA(b);if e!=nil||r.Cleanup!=0||r.Recovery!=4||r.Status!=26||r.RINT!=0xa4{t.Fatalf("%+v %v",r,e)}
 w(107,6);if _,e=parseIDMA(b);e==nil{t.Fatal("unconfirmed cleanup reported as complete")}
}

func TestSDMSCHandoff(t *testing.T){
 b:=validIDMA();w:=func(i int,x uint32){binary.LittleEndian.PutUint32(b[i*4:],x)}
 w(2,6);w(14,0);w(15,0);w(16,0);w(104,0);w(105,0);w(107,0);w(108,0);w(109,0);w(110,0);w(111,0);w(113,1)
 r,e:=parseIDMAMode(b,true);if e!=nil||r.Handoff!=1||r.Cleanup!=1{t.Fatalf("%+v %v",r,e)}
 if _,e=parseIDMA(b);e==nil{t.Fatal("diagnostics accepted a terminal handoff")}
 for _,tc:=range []struct{i int;v uint32}{{113,0},{22,0},{8,0x8140030b},{2,9},{12,0},{18,43},{104,1},{5,0},{1,26}}{
  bad:=append([]byte(nil),b...);binary.LittleEndian.PutUint32(bad[tc.i*4:],tc.v)
  if _,e=parseIDMAMode(bad,true);e==nil{t.Fatalf("bad handoff field %d accepted",tc.i)}
 }
}
