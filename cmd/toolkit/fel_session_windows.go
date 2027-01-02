package main

import (
 "fmt"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest"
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

// Resolve identity before any SRAM/DRAM/SD preparation. On a broken SID
// read do not reuse that transport; only a fresh verified FEL open permits
// random identity fallback. Invalid but successfully read SID also falls back.
func openIdentitySession(key string,mode usbtest.Mode)(t *winusb.Transport,v fel.Version,id usbtest.Identity,retry bool,err error){
 t,v,retry,err=openFELSession(key)
 if err!=nil{return}
 if err=t.SetTimeout(3000);err!=nil{t.Close();return nil,v,id,true,err}
 sid,e:=fel.ReadSID(t,v)
 if e!=nil{
  t.Close()
  t,v,retry,err=openFELSession(key)
  if err!=nil{return}
  sid=[16]byte{}
 }
 id,err=usbtest.NewIdentity(sid,mode)
 if err!=nil{t.Close();return nil,v,id,true,err}
 return t,v,id,true,nil
}
func identityDescription(id usbtest.Identity)string{
 if id.Stable{return "USB Serial: "+id.Serial+" (SID-derived)"}
 return "USB Serial: "+id.Serial+" (SID unavailable; random session fallback)"
}
