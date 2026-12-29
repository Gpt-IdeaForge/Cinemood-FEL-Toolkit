package sd

import (
 "encoding/binary"
 "testing"
)
func validIDMA()[]byte{
 b:=make([]byte,0x200);w:=func(i int,x uint32){binary.LittleEndian.PutUint32(b[i*4:],x)}
 w(0,0x36414453);w(2,9);w(3,18);w(4,0x400c);w(5,0x102);w(8,0x8130030b);w(9,1);w(10,0x90041811);w(11,1);w(12,0xff);w(13,3);w(14,16*1024*1024);w(15,18000000);w(16,19000000);w(18,42);w(21,42);w(22,1);w(23,8)
 b[96+13]=2;b[160+16]=1
 for i:=0;i<8;i++{w(56+6*i,0x8100030b|uint32(i)<<20);w(58+6*i,0x400c);w(59+6*i,0x102)}
 return b
}
func TestIDMAResult(t *testing.T){
 b:=validIDMA();r,e:=parseIDMA(b);if e!=nil||r.Rate(r.Ticks1)<22||r.Rate(r.Ticks1)>23{t.Fatalf("%+v %v",r,e)}
 for _,tc:=range []struct{i int;v uint32}{{15,1},{16,0},{22,0},{14,512},{12,0},{13,8},{23,7},{10,0},{3,25},{1,27}}{
  b=validIDMA();binary.LittleEndian.PutUint32(b[tc.i*4:],tc.v)
  if _,e=parseIDMA(b);e==nil{t.Fatalf("bad field %d accepted",tc.i)}
 }
}
