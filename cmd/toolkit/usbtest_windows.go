package main

import(
 "fmt"
 "strings"
 "time"
 "unsafe"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)
type usbTestEvent struct{sent bool; err error; at time.Time; rtc uint32; rtcKnown bool}
var(
 usbTestActive,usbTestStarted,usbTestSession bool
 usbTestSerial,usbTestKey,usbTestLastLine,usbTestRendered string
 usbTestGeneration uint64
 usbTestWait time.Time
 usbTestEvents=make(chan usbTestEvent,1)
 usbTestLines []string
)
func resetUSBTest(){
 usbTestActive=false;usbTestStarted=false;usbTestSession=false
 usbTestSerial="";usbTestKey="";usbTestLastLine="";usbTestRendered="";usbTestLines=nil
 usbTestWait=time.Time{}
}
func usbTestLine(s string){
 if len(usbTestLines)>=100{usbTestLines=usbTestLines[1:]}
 usbTestLines=append(usbTestLines,time.Now().Format("15:04:05")+" | "+s)
}
func recordUSBTest(r result){
 if page!=5||!usbTestSession{return}
 line:=r.state
 if r.detail!=""{line+=" | "+r.detail}
 if line!=usbTestLastLine{usbTestLastLine=line;usbTestLine(line)}
}
func usbTestBody()string{
 if usbTestActive{return tr("Загрузка USB-помощника в SRAM. Не отключайте кабель.","Uploading the USB helper to SRAM. Do not disconnect the cable.")}
 if usbTestSession{
  if last.state=="usbtest"{return tr("Windows обнаружила USB Mass Storage без носителя. Для возврата в FEL удерживайте «Вправо» около 3 секунд (экспериментально). Буква диска не предусмотрена.","Windows detected USB Mass Storage without media. Hold Right for about 3 seconds to return to FEL (experimental). No drive letter is expected.")}
  if last.state=="ready"&&!dirty{return tr("FEL снова подтверждён. Можно повторить тест или вернуться назад.","FEL is verified again. Repeat the test or go back.")}
  return tr("Ожидаем USB Mass Storage или возврат в FEL. Если удержание «Вправо» не помогло, выключите кубик и снова войдите в FEL вручную.","Waiting for USB Mass Storage or FEL re-entry. If holding Right does not help, power off and enter FEL manually.")
 }
 return tr("Тест USB Full Speed без карты и без диска. Драйвер USBSTOR должен определить съёмное устройство без носителя. Содержимое SD не затрагивается.","USB Full Speed test without a card backend or disk. USBSTOR should identify a removable device without media. SD contents are not accessed.")
}
func queueUSBTest(){
 if page!=5||dirty||last.state!="ready"||operationActive(){return}
 g,key:=generation,last.key
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Запустить USB-тест без носителя? FEL временно исчезнет. Для возврата удерживайте «Вправо» около 3 секунд. При неудаче войдите в FEL вручную. SD и PMIC не используются.","Start the no-media USB test? FEL will disappear temporarily. Hold Right for about 3 seconds to return. If unsuccessful, enter FEL manually. SD and PMIC are not used.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||dirty||last.state!="ready"||last.key!=key{return}
 serial,e:=usbtest.Serial();if e!=nil{usbTestLine(e.Error());render();return}
 resetUSBTest();usbTestSerial=serial;usbTestKey=key;usbTestGeneration=g
 usbTestActive=true;usbTestLine("USB FS / MSC no medium / "+serial)
 render();maybeStartUSBTest()
}
func maybeStartUSBTest(){
 if !usbTestActive||usbTestStarted||busy{return}
 if dirty||page!=5||generation!=usbTestGeneration||last.state!="ready"||last.key!=usbTestKey{
  usbTestActive=false;usbTestLine("Cancelled: connection changed");render();return
 }
 usbTestStarted=true;key,serial:=usbTestKey,usbTestSerial
 go func(){
  ev:=runUSBTest(key,serial)
  usbTestEvents<-ev
 }()
}
func runUSBTest(key,serial string)(out usbTestEvent){
 defer func(){out.at=time.Now()}()
 code,e:=usbtest.Payload();if e!=nil{out.err=e;return}
 inv,e:=winusb.Scan();if e!=nil{out.err=e;return}
 if len(inv.FEL)!=1||felKey(inv.FEL[0])!=key||len(inv.USBTest)!=0{out.err=fmt.Errorf("FEL connection changed or another USB test device is present");return}
 t,e:=winusb.OpenExclusive(inv.FEL[0]);if e!=nil{out.err=e;return};defer t.Close()
 v,e:=fel.QueryVersion(t);if e!=nil{out.err=e;return}
 if e=t.SetTimeout(3000);e!=nil{out.err=e;return}
 // Read-only preflight of the vendor RTC FEL marker; restore the MMIO helper
 // before launching the terminal USB program. The native code checks again.
 m,e:=fel.NewMMIO(t,v);if e!=nil{out.err=e;return}
 flag,e:=m.Read32(0x01f00108)
 closeErr:=m.Close()
 if e!=nil{out.err=e;return}
 if closeErr!=nil{out.err=closeErr;return}
 out.rtc=flag;out.rtcKnown=true
 out.sent,out.err=fel.LaunchUSBTest(t,v,code,serial)
 return
}
func handleUSBTest(){
 select{
 case ev:=<-usbTestEvents:
  usbTestActive=false;usbTestStarted=false;usbTestSession=true
  if ev.rtcKnown{
   if ev.rtc==0||ev.rtc==0x5aa5a55a{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key FEL return enabled (experimental)",ev.rtc))}
   else{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key return disabled: existing boot flag",ev.rtc))}
  }
  if ev.sent{usbTestLine("EXECUTE sent; waiting for Windows USB enumeration")}
  if ev.err!=nil{usbTestLine(ev.err.Error())}
  if !ev.sent{usbTestLine("Dispatch unconfirmed; reconnect in FEL before retrying");lastError=usbTestKey}
  // Always allow the old FEL interface to disappear before starting a scan.
  usbTestWait=time.Now().Add(3*time.Second)
  last=result{state:"usbtest_wait"};dirty=false
  render()
 default:
 }
}
func renderUSBTest(){
 visible("usbtestlog",page==5)
 if page==5{
  log:=strings.Join(usbTestLines,"\r\n")
  if log!=usbTestRendered{text("usbtestlog",log);usbTestRendered=log}
 }
}
