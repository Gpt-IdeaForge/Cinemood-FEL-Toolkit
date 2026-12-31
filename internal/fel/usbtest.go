package fel

import (
 "bytes"
 "fmt"
 "encoding/binary"
 "encoding/hex"
 "io"
)
const usbTestAddress uint32=0x2000
const usbTestSize=0x3030

// LaunchUSBTest performs only FEL SRAM operations. The terminal firmware uses verified DRAM, USB0, KEYADC and PMIC VBUS polling. No MMC or SD commands. No writes or retries after an uncertain
// transaction or after EXEC: the original FEL session no longer exists.
func LaunchUSBTest(rw io.ReadWriter,v Version,code []byte,serial string,fill bool,mib int,dma,writable,led bool)(sent bool,err error){
 if (writable&&!dma)||!RAMSizeOK(mib)||!v.Supported()||v.Scratchpad!=0x7e00||len(code)<32||len(code)>0x3000||len(serial)!=19||serial[:3]!="C4T"{return false,fmt.Errorf("invalid A33 SRAM USB test image/serial")}
 for _,c:=range serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return false,fmt.Errorf("invalid USB test serial")}}
 image:=make([]byte,usbTestSize);copy(image,code)
 binary.LittleEndian.PutUint32(image[0x3000:],0x374d4152)
 binary.LittleEndian.PutUint32(image[0x3004:],uint32(mib)*2048)
 if fill{binary.LittleEndian.PutUint32(image[0x3008:],1)}
 copy(image[0x300c:],serial)
 cookie,_:=hex.DecodeString(serial[3:]);copy(image[0x3028:],cookie)
 // Serial is generated with crypto/rand per session; use its non-secret
 // bytes to seed the ARM test-data PRNG. Ensure a nonzero xorshift state.
 seed,_:=RAMSeed(serial)
 binary.LittleEndian.PutUint32(image[0x3020:],seed)
 var flags uint32;if dma{flags|=1};if writable{flags|=2};if led{flags|=4};binary.LittleEndian.PutUint32(image[0x3024:],flags)
 return launchUSBImage(rw,image)
}

// LaunchSDMSC defaults to RO; only an explicitly approved writable session sets bit 1.
// The separate payload receives verified physical card block count, RCA, CRC and serial.
func LaunchSDMSC(rw io.ReadWriter,v Version,code []byte,serial string,blocks,rca,crc0 uint32,writable,led bool)(bool,error){
 if !v.Supported()||v.Scratchpad!=0x7e00||len(code)<32||len(code)>0x3000||len(serial)!=19||serial[:3]!="C4T"||blocks<32768||rca==0||rca&0xffff!=0{return false,fmt.Errorf("invalid A33 SD MSC image/configuration")}
 for _,c:=range serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return false,fmt.Errorf("invalid USB session serial")}}
 image:=make([]byte,usbTestSize);copy(image,code)
 binary.LittleEndian.PutUint32(image[0x3000:],0x37434453)
 binary.LittleEndian.PutUint32(image[0x3004:],blocks)
 binary.LittleEndian.PutUint32(image[0x3008:],rca)
 copy(image[0x300c:],serial)
 cookie,_:=hex.DecodeString(serial[3:]);copy(image[0x3028:],cookie)
 binary.LittleEndian.PutUint32(image[0x3020:],crc0)
 flags:=uint32(1);if writable{flags|=2};if led{flags|=4};binary.LittleEndian.PutUint32(image[0x3024:],flags)
 return launchUSBImage(rw,image)
}
func launchUSBImage(rw io.ReadWriter,image []byte)(sent bool,err error){
 original,e:=readMemory(rw,usbTestAddress,usbTestSize);if e!=nil{return false,e}
 if e=writeMemory(rw,usbTestAddress,image);e!=nil{return false,e}
 got,e:=readMemory(rw,usbTestAddress,usbTestSize);if e!=nil{return false,e}
 if !bytes.Equal(got,image){
  // The protocol is healthy; restore the verified original, never execute.
  if e=writeMemory(rw,usbTestAddress,original);e!=nil{return false,e}
  restored,e:=readMemory(rw,usbTestAddress,usbTestSize)
  if e!=nil||!bytes.Equal(restored,original){return false,fmt.Errorf("USB test image mismatch; SRAM restore unconfirmed: %v",e)}
  return false,fmt.Errorf("USB test image mismatch; SRAM restored")
 }
 sent,e=execute(rw,usbTestAddress)
 if e!=nil{return sent,fmt.Errorf("USB handoff acknowledgement: %w",e)}
 return sent,nil
}
