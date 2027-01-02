package main

import (
 "strings"
 "testing"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/adbserver"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

func TestConnectionRecommendations(t *testing.T) {
 defer func(){english=false}()
 cases:=[]result{
  {state:"none"},{state:"adb"},{state:"adb_server"},{state:"adb_driver"},{state:"adb_auth"},{state:"adb_offline"},{state:"adb_multiple"},{state:"adb_connecting"},{state:"unknown"},{state:"transition"},{state:"driver",driver:"—"},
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
  show:=r.state=="adb_server"||r.state=="adb"||r.state=="adb_auth"||r.state=="adb_offline"||r.state=="adb_multiple"||r.state=="adb_driver"
  if ru.adbAction!=show||ru.adbEnabled!=show||ru.adbEnabled!=en.adbEnabled{t.Fatalf("incorrect ADB action for %q",r.state)}
  if ru.adbAction&&(strings.Contains(ru.body,"adb reboot efex")||strings.Contains(en.body,"adb reboot efex")){t.Fatal("manual command in actionable ADB state")}
  if r.state=="error"&&(!strings.Contains(ru.body,"Переподключите")||!strings.Contains(en.body,"Reconnect")){
   t.Fatal("missing reconnection advice")
  }
 }
}

func TestEmbeddedLogos(t *testing.T){loadLogo();if ideaLogo.width!=96||ideaLogo.height!=96||len(ideaLogo.pixels)!=96*96*4{t.Fatal("invalid IdeaForge logo")};if chatLogo.width!=38||chatLogo.height!=38||len(chatLogo.pixels)!=38*38*4{t.Fatal("invalid ChatGPT logo")}}

func TestADBConnectionAlwaysActionable(t *testing.T){
 for _,c:=range []struct{
  name string
  usb []winusb.Device
  server []adbserver.Device
  state connectionState
  count int
 }{
  {"short list",nil,[]adbserver.Device{{Serial:"TEST",State:"device"}},"adb_server",1},
  {"arbitrary model",nil,[]adbserver.Device{{Serial:"TEST",State:"device",Model:"Cinemood-ONE"}},"adb_server",1},
  {"unauthorized",nil,[]adbserver.Device{{Serial:"TEST",State:"unauthorized"}},"adb_auth",1},
  {"offline",nil,[]adbserver.Device{{Serial:"TEST",State:"offline"}},"adb_offline",1},
  {"multiple server",nil,[]adbserver.Device{{Serial:"ONE",State:"device"},{Serial:"TWO",State:"device"}},"adb_multiple",2},
  {"USB no driver",[]winusb.Device{{Instance:"USB\\VID_1234&PID_5678",Problem:28}},nil,"adb_driver",1},
  {"USB WinUSB",[]winusb.Device{{Instance:"USB\\VID_1234&PID_5678",Service:"WinUSB"}},nil,"adb",1},
  {"server preferred",[]winusb.Device{{Instance:"USB\\VID_1234&PID_5678",Service:"WinUSB"}},[]adbserver.Device{{Serial:"ANY",State:"device"}},"adb_server",1},
  {"multiple USB",[]winusb.Device{{Instance:"ONE",Service:"WinUSB"},{Instance:"TWO",Service:"WinUSB"}},nil,"adb_multiple",2},
 }{t.Run(c.name,func(t *testing.T){
  r:=adbConnection(c.usb,c.server)
  if r.state!=c.state||len(r.targets)!=c.count||!viewFor(r).adbEnabled{t.Fatalf("unexpected result %+v",r)}
  if len(c.server)>0&&r.targets[0].serial!=c.server[0].Serial{t.Fatal("server target lost")}
 })}
 if r:=adbConnection(nil,nil);r.state!=""||len(r.targets)!=0{t.Fatal("unexpected target")}
}

func TestMSCDetectionWithoutLaunchSession(t *testing.T){
 d:=winusb.Device{Instance:"USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF",Started:true,StatusKnown:true,Service:"USBSTOR",DiskPresent:true,Location:"PORT-A",HardwareID:"USB\\VID_1209&PID_0001&REV_0703"}
 if r:=mscConnection(winusb.Inventory{USBTest:[]winusb.Device{d}});r.state!="usbtest"{t.Fatalf("independent disk not detected: %+v",r)}
 if r:=mscConnection(winusb.Inventory{USBTest:[]winusb.Device{d},FEL:[]winusb.Device{{}}});r.state!="multiple"{t.Fatal("ambiguous device selection")}
 d.Problem=47;d.Started=false
 if r:=mscConnection(winusb.Inventory{USBTest:[]winusb.Device{d}});r.state!="usbtest_ejected"{t.Fatal("safe ejection not recognized")}
 d.Problem=0
 if r:=mscConnection(winusb.Inventory{USBTest:[]winusb.Device{d}});r.state!="usbtest_wait"{t.Fatal("unstarted device detected as ready")}
}
func TestMSCWizardReturn(t *testing.T){
 for _,c:=range []struct{session,seen bool;state connectionState;want bool}{
  {true,false,"none",false},{true,false,"usbtest_wait",false},{true,true,"usbtest",false},
  {true,true,"usbtest_lost",true},{true,true,"usbtest_ejected",true},{true,true,"ready",true},
  {true,false,"ready",true},{false,false,"ready",false},{true,true,"scanerror",false},
 }{if got:=mscReturnToStart(c.session,c.seen,c.state);got!=c.want{t.Errorf("%+v => %v",c,got)}}
}

func TestBulkConnection(t *testing.T){
 d:=winusb.Device{Instance:"USB\\VID_1209&PID_0002\\C4T0123456789ABCDEF",Started:true,StatusKnown:true,Service:"WinUSB"}
 if r:=bulkConnection(winusb.Inventory{Bulk:[]winusb.Device{d}});r.state!="bulk_ready"{t.Fatal(r)}
 if r:=bulkConnection(winusb.Inventory{Bulk:[]winusb.Device{d},FEL:[]winusb.Device{{}}});r.state!="multiple"{t.Fatal(r)}
 d.Service="";d.Problem=28
 if r:=bulkConnection(winusb.Inventory{Bulk:[]winusb.Device{d}});r.state!="bulk_driver"{t.Fatal(r)}
}

func TestMSCLaunchDisposition(t *testing.T){
 for _,c:=range []struct{sent,retry bool;want string}{{false,false,"blocked"},{false,true,"retry"},{true,false,"wait"},{true,true,"wait"}}{
  if got:=mscLaunchDisposition(c.sent,c.retry);got!=c.want{t.Fatalf("%+v got %s",c,got)}
 }
}
func TestMSCEjectEligibilityAndStaleNode(t *testing.T){
 d:=winusb.Device{Instance:"USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF",Service:"USBSTOR",Started:true,StatusKnown:true,DiskPresent:true,Location:"PORT-A",HardwareID:"USB\\VID_1209&PID_0001&REV_0703"}
 r:=mscConnection(winusb.Inventory{USBTest:[]winusb.Device{d}})
 if !mscEjectAllowed(r,"")||!mscEjectAllowed(r,"C4T0123456789ABCDEF")||mscEjectAllowed(r,"C4T1111111111111111"){t.Fatal("MSC eject must target the exact session")}
 d.Started=false;d.Problem=47
 inv:=winusb.Inventory{USBTest:[]winusb.Device{d},FEL:[]winusb.Device{{Location:"PORT-A"}}}
 if r:=mscConnection(inv);r.state!=""{t.Fatalf("stale ejected node hides FEL: %+v",r)}
 d.StatusKnown=false;inv.USBTest[0]=d
 if r:=mscConnection(inv);r.state!="multiple"{t.Fatal("unconfirmed node ignored")}
 if mscEjectAllowed(result{state:"ready",key:d.Instance,driver:"USBSTOR"},""){t.Fatal("eject allowed in FEL")}
}

func TestRecoveryDoesNotHideADB(t *testing.T){
 defer func(){english=false}()
 gate:=scanGate{blocked:true}
 inv:=winusb.Inventory{}
 r:=nonFELConnection(gate,inv,[]adbserver.Device{{Serial:"test",State:"device"}})
 if r.state!="adb_server"||len(r.targets)!=1{t.Fatalf("ADB hidden: %+v",r)}
 for _,en:=range []bool{false,true}{
  english=en
  v:=recoveryDiscoveryView(viewFor(r),r,true,"Power monitor")
  if !v.adbAction||!v.adbEnabled||!strings.Contains(v.detail,"Power monitor"){t.Fatalf("recovery state unclear: %+v",v)}
  n:=result{state:"none"}
  v=recoveryDiscoveryView(viewFor(n),n,true,"Power monitor")
  if !strings.Contains(v.detail,"Power monitor")||v.adbEnabled{t.Fatal("missing recovery reason without device")}
 }
}

func TestEjectConfirmationByMedium(t *testing.T){
 defer func(){english=false}()
 for _,en:=range []bool{false,true}{
  english=en
  ram,sd,unknown:=mscEjectPrompt(true,false),mscEjectPrompt(true,true),mscEjectPrompt(false,false)
  if !strings.Contains(ram,"RAM")||strings.Contains(sd,"RAM")||!strings.Contains(unknown,"RAM"){t.Fatal("wrong medium warning")}
  for _,s:=range []string{ram,sd,unknown}{if strings.Contains(s,"USB Image Tool")||strings.Contains(s,"MSC"){t.Fatal("old eject prompt")}}
 }
}

func TestUSBConnectPrompts(t *testing.T){
 defer func(){english=false}()
 for _,en:=range []bool{false,true}{
  english=en
  ram:=usbConnectPrompt(864,false,false)
  want:=tr("Подключить RAM-диск 864 МиБ (чтение и запись)?","Connect RAM disk 864 MiB (read/write)?")
  if ram!=want{t.Fatalf("RAM confirmation: %s",ram)}
  if strings.Contains(usbConnectPrompt(864,true,false),"FEL"){t.Fatal("RAM prompt contains technical details")}
  if !strings.Contains(usbConnectPrompt(128,true,true),"FEL"){t.Fatal("missing SD RO transition warning")}
  if !strings.Contains(usbConnectPrompt(128,false,true),"System Volume Information"){t.Fatal("missing SD RW warning")}
 }
}
