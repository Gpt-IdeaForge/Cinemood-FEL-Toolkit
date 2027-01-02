package fel

import (
 "bytes"
 "fmt"
 "io"
)

// A33/R16 root SID is the first 128 bits at 0x01c23800. Source:
// linux-sunxi sunxi-tools soc_info.c (A33), fel_lib.c (direct read).
// No other fuse words, programming registers, helper code or writes.
const a33SIDAddress uint32=0x01c23800
func ReadSID(rw io.ReadWriter,v Version)([16]byte,error){
 var sid [16]byte
 if !v.Supported(){return sid,fmt.Errorf("SID read requires A33 FEL")}
 a,e:=readMemory(rw,a33SIDAddress,16);if e!=nil{return sid,e}
 b,e:=readMemory(rw,a33SIDAddress,16);if e!=nil{return sid,e}
 if !bytes.Equal(a,b){return sid,nil}
 copy(sid[:],a)
 // A floating/disabled bank can return all zero, all ones or one repeated word.
 if bytes.Equal(sid[:4],sid[4:8])&&bytes.Equal(sid[:4],sid[8:12])&&bytes.Equal(sid[:4],sid[12:16]){return [16]byte{},nil}
 return sid,nil
}
