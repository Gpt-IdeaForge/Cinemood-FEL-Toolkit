package main

import (
 "fmt"
 "time"
 "strings"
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
 profile int
 stage string
 report sd.Result
 check fel.MSCReadCheck
 checked bool
 started,finished time.Time
}
var(
 mscActive,mscStarted,mscSent,mscSeen bool
 mscKey,mscSerial string
 mscGeneration uint64
 mscWhen,mscWaitScanUntil time.Time
 mscLast mscEvent
 mscEvents=make(chan mscEvent,1)
 mscProfile=0
 mscHistory []string
 mscLastState,lastMSCLog string
 mscProfileLanguage=-1
 mscTraceFetched bool
 mscTraceLog string
)
type mscMode struct{fast bool;flags uint32;ru,en string}
var mscModes=[]mscMode{
 {true,0,"0 · SD 24 МГц, 4 бита, CMD17 / USB FS (рекомендуемый)","0 · SD 24 MHz, 4 bit, CMD17 / USB FS (recommended)"},
 {true,1,"1 · SD 24 МГц, 4 бита, CMD17 / USB HS","1 · SD 24 MHz, 4 bit, CMD17 / USB HS"},
 {false,0,"2 · Совместимость (USB FS / SD 12 МГц, 1 бит)","2 · Compatibility (USB FS / SD 12 MHz, 1 bit)"},
}
func renderMSCProfiles(){
 lang:=0;if english{lang=1}
 if mscProfileLanguage==lang{return}
 h:=controls["mscprofile"]
 send.Call(h,0x014b,0,0) // CB_RESETCONTENT
 for _,p:=range mscModes{send.Call(h,0x0143,0,uintptr(unsafe.Pointer(w(tr(p.ru,p.en)))))}
 send.Call(h,0x014e,uintptr(mscProfile),0) // CB_SETCURSEL
 mscProfileLanguage=lang
}
func selectMSCProfile(){
 if page!=5||mscActive||dirty||last.state!="ready"{return}
 i,_,_:=send.Call(controls["mscprofile"],0x0147,0,0)
 if i<uintptr(len(mscModes)){mscProfile=int(i)}
}
func mscRecord(r result){
 if !mscSent{return}
 line:=r.state
 if r.detail!=""{line+=" | "+strings.ReplaceAll(r.detail,"\r\n"," | ")}
 if r.driver!=""{line+=" | "+r.driver}
 if r.problem!=0{line+=fmt.Sprintf(" | PnP %d",r.problem)}
 if line==mscLastState{return};mscLastState=line
 if len(mscHistory)>=24{mscHistory=mscHistory[1:]}
 mscHistory=append(mscHistory,time.Now().Format("15:04:05")+" | "+line)
}
func formatMSCLog()string{
 if mscLast.started.IsZero(){if mscLast.err!=nil{return mscLast.err.Error()};return ""}
 e:=mscLast
 var b strings.Builder
 fmt.Fprintf(&b,"%s — %s | %.1f s\r\n%s\r\n",e.started.Format("15:04:05"),e.finished.Format("15:04:05"),e.finished.Sub(e.started).Seconds(),tr(mscModes[e.profile].ru,mscModes[e.profile].en))
 fmt.Fprintf(&b,"%s: %s\r\n",tr("Этап","Stage"),e.stage)
 if e.report.HandoffStage!=""{fmt.Fprintf(&b,"SD: %s | CMD%d | status %d | RINT %08X | OCR %08X\r\n",e.report.HandoffStage,e.report.Command,e.report.Status,e.report.RINT,e.report.OCR)}
 if e.report.Capacity>0{fmt.Fprintf(&b,"CID %X | %.2f GB\r\n",e.report.CID,float64(e.report.Capacity)/1e9)}
 if e.report.EndMode.Hz!=0{fmt.Fprintf(&b,"%s\r\n",formatBusMode(e.report.EndMode))}
 if e.checked{
  c:=e.check;fmt.Fprintf(&b,"MSC reader: status %d | blocks %d | CRC32 LBA0 %08X | LBA16 %08X | LBA2048 %08X | IRQ %08X | R1 %08X\r\n",c.Status,c.Blocks,c.FirstCRC,c.SecondCRC,c.ThirdCRC,c.IRQ,c.R1)
 }
 if e.sent{b.WriteString(tr("EXECUTE отправлен. Подтверждение диска только по данным Windows.\r\n","EXECUTE sent. Disk confirmation requires Windows evidence.\r\n"))}
 if e.err!=nil{fmt.Fprintf(&b,"%s: %v\r\n",tr("Ошибка","Error"),e.err)}
 for _,line:=range mscHistory{b.WriteString(line+"\r\n")}
 if mscTraceLog!=""{b.WriteString("\r\n"+mscTraceLog+"\r\n")}
 return strings.TrimSpace(b.String())
}
func resetMSCView(){
 mscActive=false;mscStarted=false;mscSent=false;mscSeen=false
 mscKey="";mscSerial="";mscLast=mscEvent{};mscWhen=time.Time{}
 mscWaitScanUntil=time.Time{};mscProfile=0;mscProfileLanguage=-1;mscTraceFetched=false;mscTraceLog="";mscHistory=nil;mscLastState="";lastMSCLog=""
}
func queueMSC(){
 if page!=5||operationActive()||dirty||last.state!="ready"{return}
 g,key:=generation,last.key
 prompt:=tr("Запустить экспериментальный USB-накопитель только для чтения?\r\n\r\nFEL временно исчезнет. Windows должна подключить карту через USBSTOR. Для возврата в FEL безопасно извлеките накопитель. Не соглашайтесь на форматирование.\r\n\r\nРежим предназначен для частного тестирования.","Start the experimental read-only USB disk?\r\n\r\nFEL will temporarily disappear. Windows should connect the card through USBSTOR. Safely eject the disk to return to FEL. Do not accept formatting prompts.\r\n\r\nThis mode is for private testing.")
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||dirty||last.state!="ready"||last.key!=key||operationActive(){return}
 serial,e:=msc.Serial();if e!=nil{mscLast.err=e;render();return}
 selectMSCProfile()
 mscSerial=serial;mscKey=key;mscGeneration=g;mscLast=mscEvent{};mscTraceFetched=false;mscTraceLog="";mscHistory=nil;mscLastState="";lastMSCLog=""
 mscActive=true;mscStarted=false;mscSent=false;mscSeen=false;mscWhen=time.Now()
 render();maybeStartMSC()
}
func maybeStartMSC(){
 if !mscActive||mscStarted||busy{return}
 if dirty||page!=5||generation!=mscGeneration||last.state!="ready"||last.key!=mscKey{
  mscActive=false;render();return
 }
 mscStarted=true;key,serial,profile:=mscKey,mscSerial,mscProfile
 go func(){mscEvents<-runMSC(key,serial,profile)}()
}
func runMSC(key,serial string,profile int)(out mscEvent){
 out.started=time.Now();out.profile=profile;out.stage="Payload"
 defer func(){out.finished=time.Now()}()
 mode:=mscModes[profile]
 code,e:=msc.Payload();if e!=nil{out.err=e;return}
 out.stage="PnP scan"
 inv,e:=winusb.Scan();if e!=nil{out.err=e;return}
 if len(inv.FEL)!=1||len(inv.MSC)!=0||felKey(inv.FEL[0])!=key{out.err=fmt.Errorf("FEL device changed or another test USB disk is attached");return}
 out.stage="FEL open"
 t,e:=winusb.OpenExclusive(inv.FEL[0]);if e!=nil{out.err=e;return}
 defer t.Close()
 v,e:=fel.QueryVersion(t)
 if e!=nil{out.err=e;out.blocked=true;return}
 if !v.Supported(){out.err=fmt.Errorf("unsupported SoC or FEL protocol");return}
 m,e:=fel.NewMMIO(t,v);if e!=nil{out.err=e;out.blocked=true;return}
 defer func(){if e:=m.Close();e!=nil{out.blocked=true;out.err=fmt.Errorf("FEL restore: %w (previous result: %v)",e,out.err)}}()
 out.stage="PMIC / SD rail"
 p,e:=power.Open(m);if e!=nil{out.err=e;return}
 if e=p.CheckSDRail();e!=nil{out.err=e;return}
 if e=t.SetTimeout(30000);e!=nil{out.err=e;return}
 out.stage="SD preflight"
 r,e:=sd.Handoff(m,mode.fast,func(r sd.Result)(bool,error){
  if r.Capacity%512!=0||r.Capacity/512<=2048||r.Capacity/512>0xffffffff{return false,fmt.Errorf("unsupported SD capacity")}
  // Test exact native MSC read routine before changing USB mode.
  out.stage="Native MSC SD reader"
  check,e:=m.TestMassStorageRead(code,uint32(r.Capacity/512),serial,r.HandoffRestore,mode.flags)
  if e!=nil{return false,e}
  out.check=check;out.checked=true
  if check.Status!=0{return false,fmt.Errorf("native MSC reader: status %d (IRQ %08X, R1 %08X)",check.Status,check.IRQ,check.R1)}
  if len(r.Sectors)!=3||check.FirstCRC!=r.Sectors[0].CRC32||check.SecondCRC!=r.Sectors[1].CRC32||check.ThirdCRC!=r.Sectors[2].CRC32{return false,fmt.Errorf("native MSC read CRC32 mismatch; USB not started")}
  out.stage="USB handoff"
  // Allow the BootROM status a short time to complete before the deliberate
  // USB disconnect; the terminal dispatch is never repeated.
  if e:=t.SetTimeout(2500);e!=nil{return false,e}
  sent,e:=m.LaunchMassStorage(code,uint32(r.Capacity/512),serial,r.HandoffRestore,mode.flags)
  out.sent=sent
  return sent,e
 })
 out.report=r;out.capacity=r.Capacity;out.clock=r.HandoffClock;out.width=r.HandoffWidth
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
 if mscActive{return tr("Проверяем SD и нативное чтение. Не отключайте кабель.","Checking SD and native reads. Do not disconnect the cable.")}
 if mscSent{
  if r.state=="msc"&&mscMatches(r.key){
   return fmt.Sprintf(tr("Windows создала интерфейс диска. Ёмкость по CSD: %.2f ГБ. SD: %.1f МГц / %d бит.\r\nФактическую доступность проверьте в «Управлении дисками». Только чтение.","Windows created a disk interface. CSD capacity: %.2f GB. SD: %.1f MHz / %d-bit.\r\nCheck actual availability in Disk Management. Read only."),float64(mscLast.capacity)/1e9,float64(mscLast.clock)/1e6,mscLast.width)
  }
  if r.state=="msc"&&!mscMatches(r.key){return tr("Обнаружен другой тестовый накопитель. Не используйте его как текущий кубик.","A different test USB disk was detected. Do not treat it as the current projector.")}
  if r.state=="msc_enum"||r.state=="msc_candidate"{return tr("USB обнаружен, диск ещё не подтверждён. См. журнал.","USB detected; disk not yet confirmed. See log.")}
  if r.state=="msc_driver"&&mscMatches(r.key){return tr("USB-устройство обнаружено, ожидаем штатный драйвер USBSTOR. Не устанавливайте WinUSB для этого ID.","USB device detected; waiting for the standard USBSTOR driver. Do not install WinUSB for this ID.")}
  if r.state=="msc_multiple"{return tr("Обнаружено несколько тестовых накопителей. Отключите лишние.","Multiple test disks detected. Disconnect unrelated devices.")}
  if r.state=="ready"{return tr("Кубик снова в FEL. Можно выполнить новую попытку подключения.","Projector is back in FEL. You may attempt a new connection.")}
  if mscSeen{return tr("Накопитель исчез. Ожидаем FEL; при необходимости переподключите кабель.","Disk disappeared. Waiting for FEL; reconnect USB if needed.")}
  if time.Since(mscWhen)>25*time.Second{
   return tr("Диск не подтверждён. Скопируйте журнал. Перед повтором вернитесь в FEL.","Disk not confirmed. Copy the log. Re-enter FEL before retrying.")
  }
  return tr("Ожидаем появления нового USB-устройства 1209:0001. WinUSB для него не нужен.","Waiting for the new USB device 1209:0001. It does not need WinUSB.")
 }
 if mscLast.err!=nil{return tr("Запуск не завершён. См. журнал.","Launch did not complete. See log.")}
 return tr("Начните с режима 0: проверенный SD 24 МГц / 4 бита, CMD17.","Start with mode 0: verified SD 24 MHz / 4 bit, CMD17.")
}
