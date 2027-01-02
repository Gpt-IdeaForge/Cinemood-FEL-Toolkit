package fel
import("bytes";"testing"; "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest";"encoding/binary")
func TestUSBTestTerminalOnly(t *testing.T){
 old:=make([]byte,usbTestSize);code:=bytes.Repeat([]byte{0x42},64)
 id:=usbtest.Identity{Serial:"C4T0123456789ABCDEF",Cookie:[8]byte{9,8,7,6,5,4,3,2},Seed:0x88888888};image:=make([]byte,usbTestSize);copy(image,code);binary.LittleEndian.PutUint32(image[0x3000:],0x374d4152);binary.LittleEndian.PutUint32(image[0x3004:],262144);binary.LittleEndian.PutUint32(image[0x3008:],1);copy(image[0x300c:],id.Serial);copy(image[0x3028:],id.Cookie[:]);binary.LittleEndian.PutUint32(image[0x3020:],0x88888888);binary.LittleEndian.PutUint32(image[0x3024:],1)
 v:=Version{SoC:A33,Protocol:1,Scratchpad:0x7e00}
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image)},nil))}
 sent,e:=LaunchUSBTest(m,v,code,id,true,128,true,false,false)
 if !sent||e==nil{t.Fatalf("expected terminal dispatch then lost ack: %v %v",sent,e)}
 if !bytes.HasSuffix(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("extra command after terminal dispatch")}
 pioImage:=append([]byte(nil),image...);binary.LittleEndian.PutUint32(pioImage[0x3024:],0)
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(pioImage)},nil))}
 if sent,e=LaunchUSBTest(m,v,code,id,true,128,false,false,false);!sent||e==nil{t.Fatalf("PIO dispatch failed: %v %v",sent,e)}
 rwImage:=append([]byte(nil),image...);binary.LittleEndian.PutUint32(rwImage[0x3024:],3)
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(rwImage)},nil))}
 if sent,e=LaunchUSBTest(m,v,code,id,true,128,true,true,false);!sent||e==nil{t.Fatalf("RW dispatch failed: %v %v",sent,e)}
 ledImage:=append([]byte(nil),rwImage...);binary.LittleEndian.PutUint32(ledImage[0x3024:],7)
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(ledImage)},nil))}
 if sent,e=LaunchUSBTest(m,v,code,id,true,128,true,true,true);!sent||e==nil{t.Fatalf("LED flag dispatch: %v %v",sent,e)}
 m=&mock{input:bytes.NewReader(nil)}
 if _,e=LaunchUSBTest(m,v,code,id,true,128,false,true,false);e==nil||m.output.Len()!=0{t.Fatal("RW without DMA accepted")}
 if _,e=LaunchUSBTest(m,Version{},code,id,true,128,true,false,false);e==nil||m.output.Len()!=0{t.Fatal("wrong SoC accepted")}
 bad:=append([]byte(nil),image...);bad[0]^=1
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(bad),writeReply(),readReply(old)},nil))}
 if sent,e=LaunchUSBTest(m,v,code,id,true,128,true,false,false);sent||e==nil||bytes.Contains(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatal("corrupt image dispatched")}
}

func TestRAMSizeProfiles(t *testing.T){
 for _,m:=range RAMSizes(){
  a:=ramSampleAddresses(m)
  if len(a)!=2+2*((m+127)/128)||a[len(a)-1]!=0x48000000+uint32(m)*1024*1024-4096{t.Fatalf("bad memory range %d: %x",m,a)}
 }
 for _,m:=range []int{-1,0,64,129,513,RAMMaxMiB-1,RAMMaxMiB+1,1024}{if RAMSizeOK(m)||ramSampleAddresses(m)!=nil{t.Fatalf("accepted %d",m)}}
}

func TestRAMHashReference(t *testing.T){
 seed:=uint32(0x88888888)
 got,_:=randomHash(seed,16)
 if got!="1127151F6BAD401B4B6720CDEE04DE8242A4A4A39026C50909D527F1AE79EB23"{t.Fatalf("native PRNG reference mismatch: %s",got)}
 if _,_,e:=RAMTestHashes(0,128);e==nil{t.Fatal("zero seed accepted")}
}

func TestSDMSCTerminalOnly(t *testing.T){
 old:=make([]byte,usbTestSize);code:=bytes.Repeat([]byte{0x42},64)
 id:=usbtest.Identity{Serial:"C4T0123456789ABCDEF",Cookie:[8]byte{9,8,7,6,5,4,3,2},Seed:0x88888888};image:=make([]byte,usbTestSize);copy(image,code)
 binary.LittleEndian.PutUint32(image[0x3000:],0x37434453);binary.LittleEndian.PutUint32(image[0x3004:],242999296);binary.LittleEndian.PutUint32(image[0x3008:],0x13880000)
 copy(image[0x300c:],id.Serial);copy(image[0x3028:],id.Cookie[:]);binary.LittleEndian.PutUint32(image[0x3020:],0x160890d8);binary.LittleEndian.PutUint32(image[0x3024:],1)
 v:=Version{SoC:A33,Protocol:1,Scratchpad:0x7e00}
 m:=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image)},nil))}
 sent,e:=LaunchSDMSC(m,v,code,id,242999296,0x13880000,0x160890d8,false,false)
 if !sent||e==nil||!bytes.HasSuffix(m.output.Bytes(),reqBytes(0x102,0x2000,0)){t.Fatalf("terminal SD dispatch: %v %v",sent,e)}
 binary.LittleEndian.PutUint32(image[0x3024:],3)
 m=&mock{input:bytes.NewReader(bytes.Join([][]byte{readReply(old),writeReply(),readReply(image)},nil))}
 if sent,e=LaunchSDMSC(m,v,code,id,242999296,0x13880000,0x160890d8,true,false);!sent||e==nil{t.Fatalf("RW SD dispatch: %v %v",sent,e)}
 m=&mock{input:bytes.NewReader(nil)}
 if _,e=LaunchSDMSC(m,v,code,id,0,0x13880000,0,false,false);e==nil||m.output.Len()!=0{t.Fatal("zero-capacity SD accepted")}
 if _,e=LaunchSDMSC(m,v,code,id,242999296,1,0,false,false);e==nil||m.output.Len()!=0{t.Fatal("invalid RCA accepted")}
}
