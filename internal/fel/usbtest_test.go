package fel
import("bytes";"testing")
func TestUSBTestTerminalOnly(t *testing.T){
 old:=make([]byte,usbTestSize);code:=bytes.Repeat([]byte{0x42},64)
 serial:="C4T0123456789ABCDEF";image:=make([]byte,usbTestSize);copy(image,code);copy(image[0x2000:],serial)
 v:=Version{SoC:A33,Protocol:1,Scratchpad:0x7e00}
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image)},nil))}
 sent,e:=LaunchUSBTest(m,v,code,serial)
 if !sent||e==nil{t.Fatalf("expected terminal dispatch then lost ack: %v %v",sent,e)}
 if !bytes.HasSuffix(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("extra command after terminal dispatch")}
 m=&mock{input:bytes.NewReader(nil)}
 if _,e=LaunchUSBTest(m,Version{},code,serial);e==nil||m.output.Len()!=0{t.Fatal("wrong SoC accepted")}
 bad:=append([]byte(nil),image...);bad[0]^=1
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(bad),writeReply(),readReply(old)},nil))}
 if sent,e=LaunchUSBTest(m,v,code,serial);sent||e==nil||bytes.Contains(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("corrupt image dispatched")}
}
