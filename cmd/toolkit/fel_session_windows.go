package main

import (
 "fmt"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)
// Open a freshly enumerated, unique, exact FEL attachment exclusively. A
// pre-open failure is safely retryable; a broken protocol exchange is not.
func openFELSession(key string)(t *winusb.Transport,v fel.Version,retry bool,err error){
 inv,e:=winusb.Scan();if e!=nil{return nil,v,true,e}
 d,e:=winusb.SelectFEL(inv,key);if e!=nil{return nil,v,true,e}
 t,e=winusb.OpenExclusive(d);if e!=nil{return nil,v,true,e}
 v,e=fel.QueryVersion(t)
 if e!=nil{t.Close();return nil,v,false,e}
 if !v.Supported()||v.Scratchpad!=0x7e00{t.Close();return nil,v,true,fmt.Errorf("unsupported SoC, FEL protocol or scratchpad")}
 return t,v,true,nil
}
