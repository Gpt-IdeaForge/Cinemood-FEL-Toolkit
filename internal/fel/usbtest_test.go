package fel
import("bytes";"testing";"encoding/binary")
func TestUSBTestTerminalOnly(t *testing.T){
 old:=make([]byte,usbTestSize);code:=bytes.Repeat([]byte{0x42},64)
 serial:="C4T0123456789ABCDEF";image:=make([]byte,usbTestSize);copy(image,code);binary.LittleEndian.PutUint32(image[0x3000:],0x354d4152);binary.LittleEndian.PutUint32(image[0x3004:],262144);binary.LittleEndian.PutUint32(image[0x3008:],1);copy(image[0x300c:],serial)
 v:=Version{SoC:A33,Protocol:1,Scratchpad:0x7e00}
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image)},nil))}
 sent,e:=LaunchUSBTest(m,v,code,serial,true)
 if !sent||e==nil{t.Fatalf("expected terminal dispatch then lost ack: %v %v",sent,e)}
 if !bytes.HasSuffix(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("extra command after terminal dispatch")}
 m=&mock{input:bytes.NewReader(nil)}
 if _,e=LaunchUSBTest(m,Version{},code,serial,true);e==nil||m.output.Len()!=0{t.Fatal("wrong SoC accepted")}
 bad:=append([]byte(nil),image...);bad[0]^=1
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(bad),writeReply(),readReply(old)},nil))}
 if sent,e=LaunchUSBTest(m,v,code,serial,true);sent||e==nil||bytes.Contains(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("corrupt image dispatched")}
}
