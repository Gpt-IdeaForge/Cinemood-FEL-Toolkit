package usbtest

import (
 "crypto/rand"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "fmt"
 "strings"
)

type Mode string
const (
 RAM Mode="ram"
 SD Mode="sd"
 Bulk Mode="bulk"
)
type Identity struct{
 Serial string
 Cookie [8]byte
 Seed uint32
 Stable bool
}
func stableSerial(sid [16]byte,mode Mode)string{
 if sid==([16]byte{}){return ""}
 h:=sha256.New()
 h.Write([]byte("Cinemood-FEL-Toolkit/USB-SID/v1/"+string(mode)+"\x00"))
 h.Write(sid[:])
 return "C4T"+strings.ToUpper(hex.EncodeToString(h.Sum(nil)[:8]))
}
func NewIdentity(sid [16]byte,mode Mode)(Identity,error){
 var id Identity
 if mode!=RAM&&mode!=SD&&mode!=Bulk{return id,fmt.Errorf("invalid USB identity mode")}
 id.Serial=stableSerial(sid,mode);id.Stable=id.Serial!=""
 if !id.Stable{var e error;id.Serial,e=Serial();if e!=nil{return id,e}}
 // Both generated separately from the serial and from one another.
 for id.Cookie==([8]byte{}){if _,e:=rand.Read(id.Cookie[:]);e!=nil{return id,e}}
 var seed [4]byte
 for id.Seed==0{if _,e:=rand.Read(seed[:]);e!=nil{return id,e};id.Seed=binary.LittleEndian.Uint32(seed[:])}
 return id,nil
}
func (id Identity) Valid()bool{
 if len(id.Serial)!=19||!strings.HasPrefix(id.Serial,"C4T")||id.Cookie==([8]byte{})||id.Seed==0{return false}
 for _,c:=range id.Serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return false}}
 return true
}
