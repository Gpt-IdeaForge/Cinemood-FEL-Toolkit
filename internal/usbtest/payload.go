package usbtest
import (
 "crypto/rand"
 _ "embed"
 "encoding/base64"
 "encoding/hex"
 "fmt"
 "strings"
)
//go:embed payload.b64
var encoded string
func Payload()([]byte,error){
 b,e:=base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
 if e!=nil||len(b)<32||len(b)>0x3000{return nil,fmt.Errorf("USB test firmware not built or invalid")}
 return b,nil
}
func Serial()(string,error){
 var b [8]byte
 if _,e:=rand.Read(b[:]);e!=nil{return "",e}
 return "C4T"+strings.ToUpper(hex.EncodeToString(b[:])),nil
}

//go:embed dram_init.b64
var dramEncoded string
func DRAMInit()([]byte,error){return base64.StdEncoding.DecodeString(strings.TrimSpace(dramEncoded))}

//go:embed bulk.b64
var bulkEncoded string
func BulkPayload()([]byte,error){
 b,e:=base64.StdEncoding.DecodeString(strings.TrimSpace(bulkEncoded))
 if e!=nil||len(b)<32||len(b)>0x3000{return nil,fmt.Errorf("USB Bulk firmware not built or invalid")}
 return b,nil
}

//go:embed sdmsc.b64
var sdEncoded string
func SDPayload()([]byte,error){
 b,e:=base64.StdEncoding.DecodeString(strings.TrimSpace(sdEncoded))
 if e!=nil||len(b)<32||len(b)>0x3000{return nil,fmt.Errorf("read-only SD MSC firmware not built or invalid")}
 return b,nil
}
