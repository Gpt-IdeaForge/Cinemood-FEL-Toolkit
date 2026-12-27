package fel

import (
 "crypto/sha256"
 "encoding/binary"
 "fmt"
 "strconv"
)

// RAMSeed derives the exact nonsecret xorshift32 initial state used by
// ramdisk.c, independent of the USB transport or random file contents.
func RAMSeed(serial string)(uint32,error){
 if len(serial)!=19||serial[:3]!="C4T"{return 0,fmt.Errorf("invalid RAM disk serial")}
 raw,e:=strconv.ParseUint(serial[3:],16,64);if e!=nil{return 0,e}
 seed:=uint32(raw)^uint32(raw>>32);if seed==0{seed=0x4973769b}
 return seed,nil
}

func randomHash(seed uint32,bytes int)(string,uint32){
 h:=sha256.New()
 var buffer [64*1024]byte
 for bytes>0{
  n:=len(buffer);if bytes<n{n=bytes}
  for i:=0;i<n;i+=4{
   seed^=seed<<13;seed^=seed>>17;seed^=seed<<5
   binary.LittleEndian.PutUint32(buffer[i:i+4],seed)
  }
  _,_=h.Write(buffer[:n]);bytes-=n
 }
 return fmt.Sprintf("%X",h.Sum(nil)),seed
}

// RAMTestHashes predicts both hashes on the PC, independently of DMA/PIO.
// The second file continues the first file's noncryptographic stream.
func RAMTestHashes(serial string,mib int)(bench,large string,err error){
 if !RAMSizeOK(mib){return "","",fmt.Errorf("invalid RAM disk size")}
 seed,e:=RAMSeed(serial);if e!=nil{return "","",e}
 bench,seed=randomHash(seed,32*1024*1024)
 large,_=randomHash(seed,mib*1024*1024/2)
 return bench,large,nil
}
