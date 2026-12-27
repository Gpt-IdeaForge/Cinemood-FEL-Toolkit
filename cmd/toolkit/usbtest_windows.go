package main

import(
 "fmt"
 "strings"
 "time"
 "unsafe"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)
type usbTestEvent struct{sent bool; err error; at time.Time; rtc uint32; rtcKnown bool; dram string}
var(
 usbTestActive,usbTestStarted,usbTestSession bool
 usbTestSerial,usbTestKey,usbTestLastLine,usbTestRendered string
 usbTestGeneration uint64
 usbTestWait time.Time
 usbTestEvents=make(chan usbTestEvent,1)
 usbTestLines []string
 usbFill=true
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
 if usbTestActive{return tr("Подготовка DRAM и USB. Не отключайте кабель.","Preparing DRAM and USB. Do not disconnect the cable.")}
 if usbTestSession{
  if last.state=="usbtest"{return tr("Windows обнаружила USBSTOR. Проверьте диск 128 МиБ в «Управлении дисками». Для выхода: безопасное извлечение, «Вправо» около 3 секунд или отключение кабеля.","Windows detected USBSTOR. Check for a 128 MiB disk in Disk Management. To exit: safe eject, hold Right for about 3 seconds, or unplug the cable.")}
  if last.state=="ready"&&!dirty{return tr("FEL снова подтверждён. Можно снова подключить диск или вернуться назад.","FEL is verified again. Reconnect the disk or go back.")}
  return tr("Ожидаем USB Mass Storage или возврат в FEL. Если удержание «Вправо» не помогло, выключите кубик и снова войдите в FEL вручную.","Waiting for USB Mass Storage or FEL re-entry. If holding Right does not help, power off and enter FEL manually.")
 }
 return tr("RAM-диск 128 МиБ. USB 2.0 High Speed, если согласовано хостом. Данные теряются при выходе. SD и запись пока недоступны.","128 MiB RAM disk. USB 2.0 High Speed if negotiated. Data is lost on exit. SD and writes are not yet available.")
}
func queueUSBTest(){
 if page!=5||dirty||last.state!="ready"||operationActive(){return}
 g,key:=generation,last.key
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Подключить RAM-диск 128 МиБ только для чтения? Для CINEMOOD IVI A33 с 1 ГиБ DDR3L. FEL временно исчезнет; SD не используется.","Connect a 128 MiB read-only RAM disk? For CINEMOOD IVI A33 with 1 GiB DDR3L. FEL will temporarily disappear; SD is not used.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||dirty||last.state!="ready"||last.key!=key{return}
 serial,e:=usbtest.Serial();if e!=nil{usbTestLine(e.Error());render();return}
 resetUSBTest();usbTestSerial=serial;usbTestKey=key;usbTestGeneration=g
 usbTestActive=true;usbTestLine("USB 2.0 HS-capable / RAM disk RO / 262144 x 512 / "+serial)
 render();maybeStartUSBTest()
}
func maybeStartUSBTest(){
 if !usbTestActive||usbTestStarted||busy{return}
 if dirty||page!=5||generation!=usbTestGeneration||last.state!="ready"||last.key!=usbTestKey{
  usbTestActive=false;usbTestLine("Cancelled: connection changed");render();return
 }
 usbTestStarted=true;key,serial,fill:=usbTestKey,usbTestSerial,usbFill
 go func(){
  ev:=runUSBTest(key,serial,fill)
  usbTestEvents<-ev
 }()
}
func runUSBTest(key,serial string,fill bool)(out usbTestEvent){
 defer func(){out.at=time.Now()}()
 code,e:=usbtest.Payload();if e!=nil{out.err=e;return}
 inv,e:=winusb.Scan();if e!=nil{out.err=e;return}
 if len(inv.FEL)!=1||felKey(inv.FEL[0])!=key||len(inv.USBTest)!=0{out.err=fmt.Errorf("FEL connection changed or another USB test device is present");return}
 t,e:=winusb.OpenExclusive(inv.FEL[0]);if e!=nil{out.err=e;return};defer t.Close()
 v,e:=fel.QueryVersion(t);if e!=nil{out.err=e;return}
 if e=t.SetTimeout(15000);e!=nil{out.err=e;return}
 // Read-only preflight of the vendor RTC FEL marker; restore the MMIO helper
 // before launching the terminal USB program. The native code checks again.
 m,e:=fel.NewMMIO(t,v);if e!=nil{out.err=e;return}
 flag,e:=m.Read32(0x01f00108)
 if e!=nil{out.err=e;return}
 out.rtc=flag;out.rtcKnown=true
 if flag!=0&&flag!=0x5aa5a55a{_ = m.Close();out.err=fmt.Errorf("RTC boot request already present");return}
 p,e:=power.Open(m);if e==nil{e=p.CheckDRAMRail()}
 closeErr:=m.Close()
 if e!=nil{out.err=e;return}
 if closeErr!=nil{out.err=closeErr;return}
 init,e:=usbtest.DRAMInit();if e!=nil{out.err=e;return}
 out.dram,e=fel.PrepareDRAM(t,v,init);if e!=nil{out.err=e;return}
 if e=t.SetTimeout(3000);e!=nil{out.err=e;return}
 out.sent,out.err=fel.LaunchUSBTest(t,v,code,serial,fill)
 return
}
func handleUSBTest(){
 select{
 case ev:=<-usbTestEvents:
  usbTestActive=false;usbTestStarted=false;usbTestSession=true
  if ev.rtcKnown{
   if ev.rtc==0||ev.rtc==0x5aa5a55a{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key FEL return enabled (451 fresh samples)",ev.rtc))}else{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key return disabled: existing boot flag",ev.rtc))}
  }
  if ev.dram!=""{usbTestLine(ev.dram)}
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
 for _,n:=range []string{"ramradio","sdradio","ramsize","ramfill","ramro","ramlabel"}{visible(n,page==5)}
 if page==5{
  text("ramradio",tr("RAM-диск","RAM disk"));text("sdradio",tr("SD-карта (позже)","SD card (later)"))
  text("ramlabel",tr("Размер:","Size:"));text("ramfill",tr("Заполнить RAM-диск данными","Populate RAM disk with data"));text("ramro",tr("Только чтение","Read-only"))
  enabled("ramradio",false);enabled("sdradio",false);enabled("ramsize",false);enabled("ramro",false)
  enabled("ramfill",last.state=="ready"&&!dirty&&!operationActive())
  send.Call(controls["ramfill"],0xf1,boolCheck(usbFill),0)
 }
 if page==5{
  log:=strings.Join(usbTestLines,"\r\n")
  if log!=usbTestRendered{text("usbtestlog",log);usbTestRendered=log}
 }
}

func boolCheck(b bool)uintptr{if b{return 1};return 0}
