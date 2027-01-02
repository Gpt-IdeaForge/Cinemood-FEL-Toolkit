package main

import(
 "fmt"
 "strings"
 "time"
 "unsafe"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbbulk"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)
type bulkEvent struct{id usbtest.Identity;line string;done,sent,retry bool;err error}
var(
 bulkActive,bulkStarted,bulkExitPending bool
 bulkExitDeadline time.Time
 bulkAction,bulkKey,bulkPort,bulkSerial,bulkRendered string
 bulkCookie [8]byte
 bulkGeneration uint64
 bulkLines []string
 bulkEvents=make(chan bulkEvent,64)
)
func bulkLine(s string){if len(bulkLines)>=160{bulkLines=bulkLines[1:]};bulkLines=append(bulkLines,time.Now().Format("15:04:05")+" | "+s)}
func bulkConnection(inv winusb.Inventory)result{
 if len(inv.Bulk)==0{return result{}}
 if len(inv.Bulk)>1||len(inv.FEL)>0||winusb.ConflictingMSC(inv){return result{state:"multiple",detail:"FEL / MSC / Bulk: multiple devices"}}
 d:=inv.Bulk[0];if winusb.BulkSerial(d.Instance)==""{return result{}}
 state:=stateBulkReady;if d.Problem!=0||!d.StatusKnown||!d.Started||!strings.EqualFold(d.Service,"WinUSB"){state=stateBulkDriver}
 return result{state:state,key:d.Instance,port:d.Location,hardware:d.HardwareID,driver:d.Service,problem:d.Problem,detail:deviceDetail([]winusb.Device{d})}
}
func bulkView(r result)connectionView{
 v:=connectionView{detail:r.detail,heading:"USB Bulk Benchmark"}
 switch r.state{
 case "bulk_ready":
  v.status=tr("●  USB Bulk · WinUSB","●  USB Bulk · WinUSB")
  v.body=tr("Тестовый интерфейс подключён. Можно измерять USB. Для возврата в FEL удерживайте «Вправо».","Test interface connected. Ready to measure USB. Hold Right to return to FEL.")
 case "bulk_driver":
  v.status=tr("●  USB Bulk · нужен WinUSB","●  USB Bulk · WinUSB required")
  v.body=tr("Дождитесь установки WinUSB. Если Windows не установит его автоматически, в Zadig выберите только Cinemood USB Bulk с ID 1209:0002. Не меняйте драйвер FEL/MSC.","Wait for WinUSB installation. If Windows does not install it automatically, use Zadig and select only Cinemood USB Bulk with ID 1209:0002. Do not change the FEL/MSC driver.")
  v.linkText=tr("Скачать Zadig","Download Zadig");v.linkURL="https://zadig.akeo.ie/"
 default:
  v.status=tr("○  Ожидаем USB Bulk","○  Waiting for USB Bulk")
  v.body=tr("Ожидаем появления тестового интерфейса. Если он не появился, удерживайте «Вправо» или снова войдите в FEL вручную.","Waiting for the test interface. If it does not appear, hold Right or manually enter FEL again.")
 }
 return v
}
func bulkBody()string{
 if bulkExitPending{return tr("Ожидаем подтверждённый возврат в FEL (до 30 секунд).","Waiting for verified FEL return (up to 30 seconds).")}
 if bulkActive{
  switch bulkAction{case "launch":return tr("Инициализация DRAM и USB. Не отключайте кабель.","Preparing DRAM and USB. Do not disconnect the cable.")
  case "exit":return tr("Возврат в FEL…","Returning to FEL…")
  default:return tr("Измеряем передачу напрямую через WinUSB. Дождитесь окончания; данные проверяются.","Measuring direct WinUSB transfers. Wait for completion; data is verified.")}
 }
 switch last.state{
 case "ready":return tr("Прямой обмен USB, без диска и SCSI. В High Speed всегда используется двойной FIFO. Подключите тестовый интерфейс и запустите замеры.","Direct USB without a disk or SCSI. High Speed always uses double FIFO. Connect the test interface and run the measurements.")
 case "bulk_ready":return tr("Запустите тест PIO и DMA в обоих направлениях с проверкой данных. Удержание «Вправо» также возвращает в FEL.","Run PIO and DMA in both directions with data verification. Holding Right also returns to FEL.")
 case "bulk_driver","bulk_wait":return bulkView(last).body
 default:return tr("Интерфейс не обнаружен. Переподключите кубик или войдите в FEL вручную.","Interface not detected. Reconnect or manually enter FEL.")
 }
}
func renderBulk(){
 on:=page==6
 for _,n:=range []string{"runbulk","bulkexit","bulklog"}{visible(n,on)}
 visible("bulk",page==2);text("bulk","USB Bulk Benchmark")
 enabled("bulk",canUseFEL())
 if !on{return}
 ready:=canUseFEL()
 live:=last.state==stateBulkReady&&!bulkExitPending&&!dirty&&!operationActive()&&!mscEjectWaiting&&!recoveryBlocked
 enabled("runbulk",ready||live);enabled("bulkexit",live)
 label:=tr("Подключить USB Bulk","Connect USB Bulk")
 if last.state=="bulk_ready"{label=tr("Начать замеры","Start benchmark")}
 if bulkActive{label=tr("Выполняется…","Running…")}
 text("runbulk",label);text("bulkexit",tr("Вернуть в FEL","Return to FEL"))
 log:=strings.Join(bulkLines,"\r\n")
 if log!=bulkRendered{text("bulklog",log);bulkRendered=log}
}
func queueBulk(exit bool){
 if page!=6||dirty||operationActive()||recoveryBlocked||bulkExitPending{return}
 kind:=""
 if canUseFEL()&&!exit{kind="launch"}else if last.state=="bulk_ready"{kind="bench";if exit{kind="exit"}}
 if kind==""{return}
 g,key:=generation,last.key
 if kind=="launch"{
  ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Загрузить временный USB Bulk Benchmark для CINEMOOD IVI A33 с 1 ГиБ DDR3L? SD-карта не используется. FEL временно исчезнет.","Load temporary USB Bulk Benchmark for CINEMOOD IVI A33 with 1 GiB DDR3L? SD is not used. FEL will temporarily disappear.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
  if ans!=6||generation!=g||!canUseFEL()||last.key!=key{return}
  bulkSerial="";bulkCookie=[8]byte{}
  bulkLine("USB Bulk | HS double FIFO requested")
 }
 bulkAction=kind;bulkKey=key;bulkPort=last.port;bulkGeneration=g;bulkActive=true;bulkStarted=false;render();maybeStartBulk()
}
func maybeStartBulk(){
 if !bulkActive||bulkStarted||busy{return}
 if dirty||page!=6||generation!=bulkGeneration||last.key!=bulkKey{
  bulkActive=false;bulkLine("Cancelled: connection changed");render();return
 }
 if bulkAction=="launch"{
  if !felAvailable(){bulkActive=false;render();return}
  if e:=beginProtected("Bulk preparation");e!=nil{bulkActive=false;bulkLine(e.Error());render();return}
 }
 bulkStarted=true;kind,key,port,cookie:=bulkAction,bulkKey,bulkPort,bulkCookie
 go func(){
  var sent,retry bool;var e error
  var id usbtest.Identity
  if kind=="launch"{sent,retry,id,e=launchBulk(key)}else{sent,e=runBulk(key,port,cookie,kind=="exit")}
  bulkEvents<-bulkEvent{done:true,sent:sent,retry:retry,id:id,err:e}
 }()
}
func bulkReport(s string){bulkEvents<-bulkEvent{line:s}}
func launchBulk(key string)(sent,retry bool,id usbtest.Identity,err error){
 code,e:=usbtest.BulkPayload();if e!=nil{return false,true,id,e}
 t,v,id,retry,e:=openIdentitySession(key,usbtest.Bulk)
 if e!=nil{return false,retry,id,e}
 defer t.Close()
 bulkReport(identityDescription(id))
 if e=t.SetTimeout(15000);e!=nil{return false,true,id,e}
 m,e:=fel.NewMMIO(t,v);if e!=nil{return false,false,id,e}
 flag,e:=m.Read32(0x01f00108)
 if e==nil&&flag!=0&&flag!=0x5aa5a55a{e=fmt.Errorf("RTC boot request already present")}
 if e==nil{p,err:=power.Open(m);e=err;if e==nil{e=p.CheckDRAMRail()}}
 closeErr:=m.Close()
 if closeErr!=nil{return false,false,id,fmt.Errorf("FEL restore: %w (previous: %v)",closeErr,e)}
 if e!=nil{return false,true,id,e}
 init,e:=usbtest.DRAMInit();if e!=nil{return false,true,id,e}
 profile,e:=fel.PrepareDRAM(t,v,init,128);if profile!=""{bulkReport(profile)};if e!=nil{return false,false,id,e}
 if e=t.SetTimeout(3000);e!=nil{return false,false,id,e}
 sent,e=fel.LaunchUSBTest(t,v,code,id,true,128,true,false,false)
 return sent,false,id,e
}
func runBulk(key,port string,expected [8]byte,exit bool)(bool,error){
 inv,e:=winusb.Scan();if e!=nil{return false,e}
 if len(inv.Bulk)!=1||inv.Bulk[0].Instance!=key||!strings.EqualFold(inv.Bulk[0].Location,port)||len(inv.FEL)!=0||winusb.ConflictingMSC(inv){return false,fmt.Errorf("USB Bulk connection changed")}
 t,e:=winusb.OpenBulk(inv.Bulk[0]);if e!=nil{return false,e};defer t.Close()
 if e=t.SetTimeout(12000);e!=nil{return false,e}
 // Query the live session over the same WinUSB handle used for the operation.
 if winusb.IndependentBulkCookie(inv.Bulk[0].HardwareID){
  var response [12]byte
  if e=t.BulkControl(0xc0,0xb3,0,0,response[:]);e!=nil{return false,e}
  cookie,x:=winusb.ParseSessionCookie(response[:]);if x!=nil{return false,x}
  if x=winusb.RequireSessionCookie(cookie,expected);x!=nil{return false,x}
 }else if expected!=([8]byte{}){return false,fmt.Errorf("Bulk session protocol changed")}

 s,e:=usbbulk.ReadStatus(t);if e!=nil{return false,e}
 if exit{return true,t.BulkControl(0x40,0xb2,0,0,nil)}
 if (s.State!=0&&s.State!=4)||s.Error!=0{return false,fmt.Errorf("native status %+v; return to FEL before retry",s)}
 if s.Packet!=uint32(t.PacketSize()){return false,fmt.Errorf("packet size mismatch")}
 mib:=32;speed:="HS";fifo:="single"
 if s.Packet==64{mib=4;speed="FS"}else if s.Packet==512&&s.Double==1{fifo="double"}else{return false,fmt.Errorf("HS double FIFO not confirmed: %+v",s)}
 bulkReport(fmt.Sprintf("%s | packet %d | FIFO %s | %d MiB per pass | WinUSB QD=1 | full integrity verification",speed,s.Packet,fifo,mib))
 // Keep established PIO and DMA IN tests first; experimental DMA OUT last.
 for _,mode:=range []int{0,2,1,3}{
  if (mode==1||mode==3)&&s.Packet!=512{bulkReport("DMA skipped: USB Full Speed");continue}
  for _,k:=range []int{4,64,1024}{
   if mode==2&&k==4{continue}
   bulkReport(fmt.Sprintf("Running mode %d | %d KiB ...",mode,k))
   r,e:=usbbulk.Benchmark(t,mode,k,mib);if e!=nil{
    if st,x:=usbbulk.ReadStatus(t);x==nil{bulkReport(fmt.Sprintf("Native status: %+v",st))}
    return false,e
   };bulkReport(r.String())
  }
 }
 return false,nil
}
func observeBulkExit(r result){
 if r.state==stateReady{bulkCookie=[8]byte{};bulkSerial=""}
 if bulkExitPending&&r.state==stateReady&&usbFlow.matchesFEL(r.key,r.port){
  bulkExitPending=false;bulkLine("FEL return verified")
 }
}
func handleBulk(){
 if bulkExitPending&&!time.Now().Before(bulkExitDeadline){
  bulkExitPending=false;bulkLine("FEL return not confirmed; use Right after activity stops")
 }
 for{
  select{case ev:=<-bulkEvents:
   if ev.line!=""{bulkLine(ev.line)}
   if ev.done{
    bulkActive=false;bulkStarted=false
    if ev.err!=nil{bulkLine("ERROR: "+ev.err.Error())}else if bulkAction=="bench"{bulkLine("PASS: verified data and native counters")}else if bulkAction=="exit"&&ev.sent{bulkLine("FEL return requested; awaiting verified connection")}
    if bulkAction=="launch"{
     if ev.sent{
      bulkSerial=ev.id.Serial;bulkCookie=ev.id.Cookie
      bulkLine("EXECUTE sent; waiting for USB enumeration")
      beginHandoff(gadgetBulk,bulkKey,bulkPort,bulkSerial)
      last=result{state:stateBulkWait};usbTestWait=time.Now().Add(2*time.Second)
     }else{
      reason:="Bulk dispatch not confirmed";if ev.err!=nil{reason=ev.err.Error()}
      finishProtected(!ev.retry,reason)
      if ev.retry{last=result{};bulkLine("Launch refused before uncertain transfer; checking FEL again")}else{last=result{state:stateBlocked,key:bulkKey,port:bulkPort,detail:reason}}
     }
    }else if bulkAction=="exit"&&ev.sent{
     // Do not infer reset from the control acknowledgement; observe actual FEL.
     bulkExitPending=true;bulkExitDeadline=time.Now().Add(enumerationTimeout)
     usbFlow.deadline=bulkExitDeadline
     last=result{state:stateBulkWait};usbTestWait=time.Now().Add(2*time.Second)
    }
    generation++;dirty=true
   }
   render()
  default:return}
 }
}
