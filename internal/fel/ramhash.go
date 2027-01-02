package fel

import (
 "crypto/sha256"
 "encoding/binary"
 "fmt"
)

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
func RAMTestHashes(seed uint32,mib int)(bench,large string,err error){
 if !RAMSizeOK(mib){return "","",fmt.Errorf("invalid RAM disk size")}
 if seed==0{return "","",fmt.Errorf("invalid RAM seed")}
 bench,seed=randomHash(seed,32*1024*1024)
 large,_=randomHash(seed,mib*1024*1024/2)
 return bench,large,nil
}
