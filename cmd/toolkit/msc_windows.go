package main

import (
 "fmt"
 "time"
 "unsafe"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/msc"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/sd"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)
type mscEvent struct{
 sent,blocked bool
 capacity uint64
 clock,width uint32
 err error
}
var(
 mscActive,mscStarted,mscSent,mscSeen bool
 mscKey,mscSerial string
 mscGeneration uint64
 mscWhen,mscWaitScanUntil time.Time
 mscLast mscEvent
 mscEvents=make(chan mscEvent,1)
)
func resetMSCView(){
 mscActive=false;mscStarted=false;mscSent=false;mscSeen=false
 mscKey="";mscSerial="";mscLast=mscEvent{};mscWhen=time.Time{}
 mscWaitScanUntil=time.Time{}
}
func queueMSC(){
 if page!=5||operationActive()||dirty||last.state!="ready"{return}
 g,key:=generation,last.key
 prompt:=tr("Запустить экспериментальный USB-накопитель только для чтения?\r\n\r\nFEL временно исчезнет. Windows должна подключить карту через USBSTOR. Для возврата в FEL безопасно извлеките накопитель. Не соглашайтесь на форматирование.\r\n\r\nРежим предназначен для частного тестирования.","Start the experimental read-only USB disk?\r\n\r\nFEL will temporarily disappear. Windows should connect the card through USBSTOR. Safely eject the disk to return to FEL. Do not accept formatting prompts.\r\n\r\nThis mode is for private testing.")
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||dirty||last.state!="ready"||last.key!=key||operationActive(){return}
 serial,e:=msc.Serial();if e!=nil{mscLast.err=e;render();return}
 mscSerial=serial;mscKey=key;mscGeneration=g;mscLast=mscEvent{}
 mscActive=true;mscStarted=false;mscSent=false;mscSeen=false;mscWhen=time.Now()
 render();maybeStartMSC()
}
func maybeStartMSC(){
 if !mscActive||mscStarted||busy{return}
 if dirty||page!=5||generation!=mscGeneration||last.state!="ready"||last.key!=mscKey{
  mscActive=false;render();return
 }
 mscStarted=true;key,serial:=mscKey,mscSerial
 go func(){mscEvents<-runMSC(key,serial)}()
}
func runMSC(key,serial string)(out mscEvent){
 code,e:=msc.Payload();if e!=nil{out.err=e;return}
 inv,e:=winusb.Scan();if e!=nil{out.err=e;return}
 if len(inv.FEL)!=1||len(inv.MSC)!=0||felKey(inv.FEL[0])!=key{out.err=fmt.Errorf("FEL device changed or another test USB disk is attached");return}
 t,e:=winusb.OpenExclusive(inv.FEL[0]);if e!=nil{out.err=e;return}
 defer t.Close()
 v,e:=fel.QueryVersion(t)
 if e!=nil{out.err=e;out.blocked=true;return}
 if !v.Supported(){out.err=fmt.Errorf("unsupported SoC or FEL protocol");return}
 m,e:=fel.NewMMIO(t,v);if e!=nil{out.err=e;out.blocked=true;return}
 defer func(){if e:=m.Close();e!=nil{out.blocked=true;out.err=fmt.Errorf("FEL restore: %w (previous result: %v)",e,out.err)}}()
 p,e:=power.Open(m);if e!=nil{out.err=e;return}
 if e=p.CheckSDRail();e!=nil{out.err=e;return}
 if e=t.SetTimeout(30000);e!=nil{out.err=e;return}
 r,e:=sd.Handoff(m,func(r sd.Result)(bool,error){
  if r.Capacity%512!=0||r.Capacity/512==0||r.Capacity/512>0xffffffff{return false,fmt.Errorf("unsupported SD capacity")}
  // Allow the BootROM status a short time to complete before the deliberate
  // USB disconnect; the terminal dispatch is never repeated.
  if e:=t.SetTimeout(2500);e!=nil{return false,e}
  sent,e:=m.LaunchMassStorage(code,uint32(r.Capacity/512),serial,r.HandoffRestore)
  out.sent=sent
  return sent,e
 })
 out.capacity=r.Capacity;out.clock=r.HandoffClock;out.width=r.HandoffWidth
 if e!=nil{out.err=e;out.blocked=!out.sent;return}
 if !out.sent{out.err=fmt.Errorf("SD initialization failed: CMD%d status %d; USB storage not started",r.Command,r.Status)}
 return
}
func handleMSCEvents(){
 select{
 case ev:=<-mscEvents:
  mscActive=false;mscStarted=false;mscLast=ev;mscSent=ev.sent;mscWhen=time.Now()
  if ev.sent{
   // Device removal/arrival is expected. Give the SRAM code time to disconnect
   // before permitting another VERSION request. The device is not yet verified.
   mscWaitScanUntil=time.Now().Add(2*time.Second)
   last=result{state:"msc_wait"};lastError="";dirty=false
  }else if ev.blocked{
   detail:="";if ev.err!=nil{detail=ev.err.Error()}
   last=result{state:"error",key:mscKey,detail:detail};lastError=mscKey;dirty=false
  }
  render()
 default:
 }
}
// The fallback is accepted only during our active handoff and only for the
// unique disk verified by its SCSI product and USB parent ancestry.
func mscMatches(key string)bool{return mscSent&&key!=""&&(key==mscSerial||key==winusb.MSCVerifiedKey)}
func mscBody(r result)string{
 if mscActive{return tr("Проверяем SD-карту и загружаем временный USB-помощник в SRAM. Не отключайте кабель.","Checking SD and loading a temporary USB helper into SRAM. Do not disconnect the cable.")}
 if mscSent{
  if r.state=="msc"&&mscMatches(r.key){
   return fmt.Sprintf(tr("USBSTOR обнаружен. Ёмкость SD: %.2f ГБ. SD: %.1f МГц / %d бит.\r\nТолько чтение. Для возврата в FEL безопасно извлеките диск.","USBSTOR detected. SD capacity: %.2f GB. SD: %.1f MHz / %d-bit.\r\nRead only. Safely eject the disk to return to FEL."),float64(mscLast.capacity)/1e9,float64(mscLast.clock)/1e6,mscLast.width)
  }
  if r.state=="msc"&&!mscMatches(r.key){return tr("Обнаружен другой тестовый накопитель. Не используйте его как текущий кубик.","A different test USB disk was detected. Do not treat it as the current projector.")}
  if r.state=="msc_driver"&&mscMatches(r.key){return tr("USB-устройство обнаружено, ожидаем штатный драйвер USBSTOR. Не устанавливайте WinUSB для этого ID.","USB device detected; waiting for the standard USBSTOR driver. Do not install WinUSB for this ID.")}
  if r.state=="msc_multiple"{return tr("Обнаружено несколько тестовых накопителей. Отключите лишние.","Multiple test disks detected. Disconnect unrelated devices.")}
  if r.state=="ready"{return tr("Кубик снова в FEL. Можно выполнить новую попытку подключения.","Projector is back in FEL. You may attempt a new connection.")}
  if mscSeen{return tr("Накопитель извлечён. Ожидаем FEL. Если Windows отключила USB-порт, переподключите кабель.","Disk ejected. Waiting for FEL. If Windows disabled the USB port, reconnect the cable.")}
  if time.Since(mscWhen)>25*time.Second{
   s:=tr("Накопитель пока не обнаружен. Проверьте Диспетчер устройств. Если его нет, отключите USB, выключите кубик и снова войдите в FEL. Автоповтора нет.","Disk not detected yet. Check Device Manager. If absent, disconnect USB, power off and re-enter FEL. No automatic retry.")
   if mscLast.err!=nil{s+="\r\n"+mscLast.err.Error()};return s
  }
  return tr("Ожидаем появления нового USB-устройства 1209:0001. WinUSB для него не нужен.","Waiting for the new USB device 1209:0001. It does not need WinUSB.")
 }
 if mscLast.err!=nil{return tr("Ошибка: ","Error: ")+mscLast.err.Error()}
 return tr("Карта будет доступна Windows как USB-диск только для чтения. USB High Speed (при поддержке); содержимое SD не меняется.\r\nПосле работы безопасно извлеките диск для возврата в FEL.","The card will be exposed to Windows as a read-only USB disk. USB High Speed (when supported); SD contents are unchanged.\r\nWhen done, safely eject the disk to return to FEL.")
}
