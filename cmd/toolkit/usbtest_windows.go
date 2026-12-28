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
type usbTestEvent struct{sent bool; err error; at time.Time; rtc uint32; rtcKnown bool; dram,benchHash,largeHash string}
var(
 usbTestActive,usbTestStarted,usbTestSession bool
 usbTestSerial,usbTestKey,usbTestLastLine,usbTestRendered string
 usbTestGeneration uint64
 usbTestWait,usbMSCInactiveSince time.Time
 usbTestEvents=make(chan usbTestEvent,1)
 usbTestLines []string
 usbFill=true
 usbDMA=true
 usbMiB=128
 usbTestSeen bool
 usbSessionMiB int
 usbSessionDMA bool
)
func resetUSBTest(){
 usbTestActive=false;usbTestStarted=false;usbTestSession=false;usbTestSeen=false;usbSessionMiB=0;usbSessionDMA=false
 usbTestSerial="";usbTestKey="";usbTestLastLine="";usbTestRendered="";usbTestLines=nil
 usbTestWait=time.Time{};usbMSCInactiveSince=time.Time{}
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
  if last.state=="usbtest"{return fmt.Sprintf(tr("Windows обнаружила USBSTOR. Проверьте диск %d МиБ в «Управлении дисками». Для выхода: безопасное извлечение, «Вправо» около 3 секунд или отключение кабеля.","Windows detected USBSTOR. Check for a %d MiB disk in Disk Management. To exit: safe eject, hold Right for about 3 seconds, or unplug the cable."),usbSessionMiB)}
  if last.state=="ready"&&!dirty{return tr("FEL снова подтверждён. Можно снова подключить диск или вернуться назад.","FEL is verified again. Reconnect the disk or go back.")}
  return tr("Ожидаем USB Mass Storage или возврат в FEL. Если удержание «Вправо» не помогло, выключите кубик и снова войдите в FEL вручную.","Waiting for USB Mass Storage or FEL re-entry. If holding Right does not help, power off and enter FEL manually.")
 }
 return fmt.Sprintf(tr("RAM-диск %d МиБ. USB DMA — экспериментальный режим High Speed; без галочки используется PIO. Данные теряются при выходе. SD и запись пока недоступны.","%d MiB RAM disk. USB DMA is experimental High Speed mode; uncheck for PIO. Data is lost on exit. SD and writes are not yet available."),usbMiB)
}
func queueUSBTest(){
 if page!=5||dirty||last.state!="ready"||operationActive(){return}
 g,key,mib,dma:=generation,last.key,usbMiB,usbDMA
 if !fel.RAMSizeOK(mib){return}
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(fmt.Sprintf(tr("Подключить RAM-диск %d МиБ только для чтения? Для CINEMOOD IVI A33 с 1 ГиБ DDR3L. FEL временно исчезнет; SD не используется.","Connect a %d MiB read-only RAM disk? For CINEMOOD IVI A33 with 1 GiB DDR3L. FEL will temporarily disappear; SD is not used."),mib)))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||dirty||last.state!="ready"||last.key!=key{return}
 serial,e:=usbtest.Serial();if e!=nil{usbTestLine(e.Error());render();return}
 resetUSBTest();usbTestSerial=serial;usbTestKey=key;usbTestGeneration=g
 usbTestActive=true;usbSessionMiB=mib;usbSessionDMA=dma
 mode:="PIO";if dma{mode="DMA requested (HS bulk reads >= 4 KiB; FS/tail PIO)"}
 usbTestLine(fmt.Sprintf("USB 2.0 HS-capable / %s / RAM disk RO / %d x 512 / %s",mode,mib*2048,serial))
 render();maybeStartUSBTest()
}
func maybeStartUSBTest(){
 if !usbTestActive||usbTestStarted||busy{return}
 if dirty||page!=5||generation!=usbTestGeneration||last.state!="ready"||last.key!=usbTestKey{
  usbTestActive=false;usbTestLine("Cancelled: connection changed");render();return
 }
 usbTestStarted=true;key,serial,fill,mib,dma:=usbTestKey,usbTestSerial,usbFill,usbSessionMiB,usbSessionDMA
 go func(){
  ev:=runUSBTest(key,serial,fill,mib,dma)
  usbTestEvents<-ev
 }()
}
func runUSBTest(key,serial string,fill bool,mib int,dma bool)(out usbTestEvent){
 defer func(){out.at=time.Now()}()
 if fill{var e error;out.benchHash,out.largeHash,e=fel.RAMTestHashes(serial,mib);if e!=nil{out.err=e;return}}
 code,e:=usbtest.Payload();if e!=nil{out.err=e;return}
 inv,e:=winusb.Scan();if e!=nil{out.err=e;return}
 if len(inv.FEL)!=1||felKey(inv.FEL[0])!=key||len(inv.USBTest)!=0||len(inv.Bulk)!=0{out.err=fmt.Errorf("FEL connection changed or another USB test device is present");return}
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
 out.dram,e=fel.PrepareDRAM(t,v,init,mib);if e!=nil{out.err=e;return}
 if e=t.SetTimeout(3000);e!=nil{out.err=e;return}
 out.sent,out.err=fel.LaunchUSBTest(t,v,code,serial,fill,mib,dma)
 return
}
func handleUSBTest(){
 select{
 case ev:=<-usbTestEvents:
  usbTestActive=false;usbTestStarted=false;usbTestSession=ev.sent
  if ev.rtcKnown{
   if ev.rtc==0||ev.rtc==0x5aa5a55a{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key FEL return enabled (451 fresh samples)",ev.rtc))}else{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key return disabled: existing boot flag",ev.rtc))}
  }
  if ev.dram!=""{usbTestLine(ev.dram)}
  if ev.sent{
   usbTestLine("EXECUTE sent; waiting for Windows USB enumeration")
   if ev.benchHash!=""{usbTestLine("Expected SHA-256 benchmark.bin: "+ev.benchHash);usbTestLine("Expected SHA-256 largefile.bin: "+ev.largeHash)}
  }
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
 for _,n:=range []string{"ramradio","sdradio","ramsize","ramfill","ramro","ramlabel","ramdma"}{visible(n,page==5)}
 if page==5{
  text("ramradio",tr("RAM-диск","RAM disk"));text("sdradio",tr("SD-карта (позже)","SD card (later)"))
  text("ramlabel",tr("Размер:","Size:"));text("ramfill",tr("Заполнить RAM-диск данными","Populate RAM disk with data"));text("ramro",tr("Только чтение","Read-only"))
  enabled("ramradio",false);enabled("sdradio",false);enabled("ramsize",last.state=="ready"&&!dirty&&!operationActive());enabled("ramro",false)
  enabled("ramfill",last.state=="ready"&&!dirty&&!operationActive())
  text("ramdma","USB DMA");enabled("ramdma",last.state=="ready"&&!dirty&&!operationActive())
  send.Call(controls["ramfill"],0xf1,boolCheck(usbFill),0);send.Call(controls["ramdma"],0xf1,boolCheck(usbDMA),0)
 }
 if page==5{
  log:=strings.Join(usbTestLines,"\r\n")
  if log!=usbTestRendered{text("usbtestlog",log);usbTestRendered=log}
 }
}

func boolCheck(b bool)uintptr{if b{return 1};return 0}

// Startup scans must recognize an independently running disk, and the wizard
// must leave the MSC tool once a running disk disappears or FEL returns.
func mscReturnToStart(session,seen bool,state string)bool{
 if !session{return false}
 if state=="ready"||state=="usbtest_ejected"{return true}
 return seen&&state!="usbtest"&&state!="usbtest_wait"&&state!="scanerror"
}
func updateMSCPage(r result){
 if page!=5||!usbTestSession{return}
 if r.state=="usbtest"{usbTestSeen=true}
 if mscReturnToStart(usbTestSession,usbTestSeen,r.state){
  resetUSBTest();page=1
 }
}
func selectRAMSize(){
 if page!=5||operationActive()||dirty||last.state!="ready"{return}
 i,_,_:=send.Call(controls["ramsize"],0x147,0,0) // CB_GETCURSEL
 if i<3{usbMiB=[]int{128,256,512}[i];render()}
}
