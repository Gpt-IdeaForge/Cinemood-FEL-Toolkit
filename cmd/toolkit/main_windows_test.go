package main

import (
 "strings"
 "testing"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
)

func TestConnectionRecommendations(t *testing.T) {
 defer func(){english=false}()
 cases:=[]result{
  {state:"none"},{state:"adb"},{state:"adb",nativeADB:true},{state:"adb_verified"},{state:"adb_driver"},{state:"adb_auth"},{state:"adb_offline"},{state:"adb_multiple"},{state:"adb_connecting"},{state:"unknown"},{state:"transition"},{state:"driver",driver:"—"},
  {state:"openerror",detail:"CreateFile: access denied"},
  {state:"error",detail:"FEL acknowledgement"},
  {state:"multiple"},{state:"scanerror",detail:"USB error"},
  {state:"unsupported",ver:fel.Version{SoC:0x1680,Protocol:1}},
  {state:"ready",ver:fel.Version{SoC:fel.A33,Protocol:1}},
  {},
 }
 for _,r:=range cases {
  english=false; ru:=viewFor(r)
  english=true; en:=viewFor(r)
  if ru.status==""||ru.heading==""||ru.body==""||en.status==""||en.heading==""||en.body==""{
   t.Fatalf("incomplete view for %q",r.state)
  }
  if ru.status==en.status||ru.heading==en.heading||ru.body==en.body {
   t.Fatalf("missing translation for %q",r.state)
  }
  if (ru.linkURL=="")!=(en.linkURL=="")||ru.adbAction!=en.adbAction {
   t.Fatalf("inconsistent recommendations for %q",r.state)
  }
  if r.state=="driver"&&(ru.linkURL!="https://zadig.akeo.ie/"||en.linkURL!=ru.linkURL||
   !strings.Contains(ru.body,"1F3A:EFE8")||!strings.Contains(en.body,"1F3A:EFE8")){
   t.Fatal("missing driver safety guidance")
  }
  show:=r.state=="adb_verified"||r.state=="adb"||r.state=="adb_auth"||r.state=="adb_offline"||r.state=="adb_multiple"
  if ru.adbAction!=show||ru.adbEnabled!=(r.state=="adb_verified"||r.nativeADB)||ru.adbEnabled!=en.adbEnabled{t.Fatalf("incorrect ADB action for %q",r.state)}
  if ru.adbAction&&(strings.Contains(ru.body,"adb reboot efex")||strings.Contains(en.body,"adb reboot efex")){t.Fatal("manual command in actionable ADB state")}
  if r.state=="error"&&(!strings.Contains(ru.body,"Переподключите")||!strings.Contains(en.body,"Reconnect")){
   t.Fatal("missing reconnection advice")
  }
 }
}

func TestEmbeddedLogos(t *testing.T){loadLogo();if ideaLogo.width!=96||ideaLogo.height!=96||len(ideaLogo.pixels)!=96*96*4{t.Fatal("invalid IdeaForge logo")};if chatLogo.width!=38||chatLogo.height!=38||len(chatLogo.pixels)!=38*38*4{t.Fatal("invalid ChatGPT logo")}}
