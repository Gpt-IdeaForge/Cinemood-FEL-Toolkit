package msc

import (
 "crypto/rand"
 "encoding/base64"
 "encoding/hex"
 _ "embed"
 "fmt"
 "strings"
)
//go:embed payload.b64
var payload string

func Payload()([]byte,error){
 b,e:=base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
 if e!=nil||len(b)<32||len(b)>0x2c00{return nil,fmt.Errorf("USB storage firmware absent or invalid; build firmware/msc/build.sh first")}
 return b,nil
}
func Serial()(string,error){
 var r [8]byte
 if _,e:=rand.Read(r[:]);e!=nil{return "",e}
 return "CFT"+strings.ToUpper(hex.EncodeToString(r[:])),nil
}
