package main

import(
 "fmt"
 "strings"
 "time"
 "unsafe"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/sd"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest"
)
type usbTestEvent struct{sent,retry bool; noCard bool; err error; at time.Time; rtc uint32; rtcKnown bool; dram,benchHash,largeHash,sdInfo string; sdBlocks uint32}
var(
 usbTestActive,usbTestStarted,usbTestSession bool
 usbTestSerial,usbTestKey,usbTestPort,usbTestLastLine,usbTestRendered string
 usbTestGeneration uint64
 usbTestWait time.Time
 usbTestEvents=make(chan usbTestEvent,1)
 usbTestLines []string
 usbTestFailure string
 usbTestNoCard,usbTestBlocked bool
 usbUseSD,usbSessionSD bool
 usbSessionBlocks uint32
 usbFill=true
 usbLED=true
 usbReadOnly=true
 usbSessionReadOnly=true
 usbMiB=fel.RAMMaxMiB
 usbTestSeen bool
 usbSessionMiB int
)
func resetUSBTest(){
 usbTestActive=false;usbTestStarted=false;usbTestSession=false;usbTestSeen=false;usbSessionMiB=0;usbSessionReadOnly=true;usbSessionSD=false;usbSessionBlocks=0
 usbTestSerial="";usbTestKey="";usbTestLastLine="";usbTestRendered="";usbTestLines=nil
 usbTestWait=time.Time{}
 usbTestFailure="";usbTestNoCard=false;usbTestBlocked=false
}
func usbTestLine(s string){
 if len(usbTestLines)>=100{usbTestLines=usbTestLines[1:]}
 usbTestLines=append(usbTestLines,time.Now().Format("15:04:05")+" | "+s)
}
func recordUSBTest(r result){
 if !usbTestSession{return}
 line:=string(r.state)
 if r.detail!=""{line+=" | "+r.detail}
 if line!=usbTestLastLine{usbTestLastLine=line;usbTestLine(line)}
}
func usbTestBody()string{
 if mscEjectActive||mscEjectWaiting||mscEjectNotice!=""{return mscEjectBody()}
 if usbTestNoCard&&felAvailable(){return tr("SD-карта не отвечает. Проверьте её наличие и подключение. Можно выбрать RAM-диск или повторить проверку без перезапуска программы.","SD card did not respond. Check the card and connection. Choose RAM disk or retry without restarting the application.")}
 if usbTestFailure!=""{return usbTestFailure}
 if usbTestActive{if usbSessionSD{return tr("Проверка SD: 50 МГц, IDMA и подготовка USB. Не отключайте кабель.","Checking SD: 50 MHz, IDMA and preparing USB. Do not disconnect the cable.")};return tr("Подготовка DRAM и USB. Не отключайте кабель.","Preparing DRAM and USB. Do not disconnect the cable.")}
 if usbTestSession{
  if last.state==stateMSCParent||last.state==stateMSCParentTimeout||last.state==stateMSCDriverTimeout{return viewFor(last).body}
  if last.state==stateHandoffTimeout||last.state==stateMismatch||last.state==stateBlocked||last.state==stateMSCLost||last.state==stateMSCEjected{return viewFor(last).body}
  if last.state=="usbtest"&&usbSessionSD{mode:=tr("чтение и запись, write-back","read/write, write-back");if usbSessionReadOnly{mode=tr("только чтение","read-only")};return fmt.Sprintf(tr("Windows обнаружила диск. SD-карта по CSD %.2f ГБ (%s). Обычное извлечение Windows сохраняет режим USB-диска для другого ПК. Кнопка Toolkit возвращает в FEL (нужны права администратора); или удерживайте «Вправо».","Windows detected a disk. SD card capacity from CSD %.2f GB (%s). Normal Windows safe removal retains USB disk mode for another PC. Toolkit eject returns to FEL (administrator rights required); or hold Right."),float64(usbSessionBlocks)*512/1e9,mode)}
  if last.state=="usbtest"{mode:=tr("чтение и запись","read/write");if usbSessionReadOnly{mode=tr("только чтение","read-only")};return fmt.Sprintf(tr("RAM-диск %d МиБ (%s). Обычное извлечение Windows сохраняет режим USB-диска и данные в RAM при питании: можно подключить к другому ПК. Кнопка Toolkit возвращает в FEL (нужны права администратора); данные RAM теряются. Или удерживайте «Вправо».","RAM disk %d MiB (%s). Normal Windows safe removal retains USB disk mode and RAM data while powered, ready for another PC. Toolkit eject returns to FEL (administrator rights required) and loses RAM data. Or hold Right."),usbSessionMiB,mode)}
  if last.state=="ready"&&!dirty{return tr("FEL снова подтверждён. Можно снова подключить диск или вернуться назад.","FEL is verified again. Reconnect the disk or go back.")}
  return tr("Ожидаем USB Mass Storage или возврат в FEL. Если удержание «Вправо» не помогло, выключите кубик и снова войдите в FEL вручную.","Waiting for USB Mass Storage or FEL re-entry. If holding Right does not help, power off and enter FEL manually.")
 }
 if usbUseSD{return tr("SD-карта: весь физический диск. MMC2 IDMA 50 МГц / 4 бита. Не форматируйте разделы.","SD card: entire physical disk. MMC2 IDMA 50 MHz / 4-bit. Do not format partitions.")}
 return fmt.Sprintf(tr("RAM-диск %d МиБ. High Speed: двойной FIFO и DMA IN/OUT. В Full Speed — PIO. Данные теряются при выходе.","%d MiB RAM disk. High Speed: double FIFO and DMA IN/OUT. Full Speed uses PIO. Data is lost on exit."),usbMiB)
}
func queueUSBTest(){
 if page!=5||!canUseFEL()||usbTestSession{return}
 g,key,mib,ro,useSD:=generation,last.key,usbMiB,usbReadOnly,usbUseSD
 if useSD{mib=128}
 if !fel.RAMSizeOK(mib){return}
 mode:=tr("чтение и запись","read/write");if ro{mode=tr("только чтение","read-only")}
 prompt:=fmt.Sprintf(tr("Подключить RAM-диск %d МиБ (%s)? Для CINEMOOD IVI A33 с 1 ГиБ DDR3L. FEL временно исчезнет; SD не используется. Все данные RAM-диска исчезнут при выходе.","Connect a %d MiB RAM disk (%s)? For CINEMOOD IVI A33 with 1 GiB DDR3L. FEL will temporarily disappear; SD is not used. All RAM disk data is lost on exit."),mib,mode)
 if useSD{prompt=tr("Подключить SD-карту только для чтения? FEL временно исчезнет.","Connect the SD card read-only? FEL will temporarily disappear.")}
 if useSD&&!ro{
  prompt=tr("ВНИМАНИЕ: экспериментальная запись на физическую SD-карту. Windows может самостоятельно записывать данные, в том числе в System Volume Information. Включён кэш отложенной записи: при внезапном отключении данные могут быть потеряны. Используйте резервную копию и безопасное извлечение. Продолжить?","WARNING: experimental write access to the physical SD card. Windows may write data by itself, including to System Volume Information. Write-back caching is enabled: sudden disconnection may lose data. Use a backup and safely eject. Continue?")
 }else if !ro{prompt+="\r\n"+tr("Запись экспериментальна. Не храните единственную копию файлов; сначала проверьте DMA OUT в USB Bulk Benchmark.","Write mode is experimental. Do not store your only copy of files; test DMA OUT in USB Bulk Benchmark first.")}
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||!canUseFEL()||last.key!=key{return}
 serial,e:=usbtest.Serial();if e!=nil{usbTestLine(e.Error());render();return}
 resetUSBTest();mscEjectNotice="";usbTestSerial=serial;usbTestKey=key;usbTestPort=last.port;usbTestGeneration=g
 usbTestActive=true;usbSessionMiB=mib;usbSessionReadOnly=ro;usbSessionSD=useSD
 access:="RW";if ro{access="RO"}
 if useSD{usbTestLine(fmt.Sprintf("USB 2.0 HS-capable / SD %s / MMC2 IDMA 50 MHz 4-bit, phase 3/3 / read 2 x 1 MiB (adaptive) / %s",access,serial));if !ro{usbTestLine("Write-back: 2 x 4 MiB / USB DMA OUT + MMC2 IDMA / FUA and flush supported")}}else{
 usbTestLine(fmt.Sprintf("USB 2.0 HS-capable / HS double FIFO + DMA IN/OUT (>= 4 KiB; FS/tail PIO) / RAM disk %s / %d x 512 / %s",access,mib*2048,serial))}
 usbTestLine(fmt.Sprintf("LED indication: %t",usbLED));render();maybeStartUSBTest()
}
func maybeStartUSBTest(){
 if !usbTestActive||usbTestStarted||busy{return}
 if !felAvailable()||page!=5||generation!=usbTestGeneration||last.key!=usbTestKey{
  usbTestActive=false;usbTestLine("Cancelled: connection changed");render();return
 }
 if e:=beginProtected("MSC preparation");e!=nil{usbTestActive=false;usbTestFailure=e.Error();usbTestLine(e.Error());render();return}
 usbTestStarted=true;key,serial,fill,mib,ro,useSD,led:=usbTestKey,usbTestSerial,usbFill,usbSessionMiB,usbSessionReadOnly,usbSessionSD,usbLED
 go func(){
  ev:=runUSBTest(key,serial,fill,mib,ro,useSD,led)
  usbTestEvents<-ev
 }()
}
func runUSBTest(key,serial string,fill bool,mib int,ro,useSD,led bool)(out usbTestEvent){
 defer func(){out.at=time.Now()}()
 out.retry=true
 if useSD{fill=false;mib=128}
 if fill{var e error;out.benchHash,out.largeHash,e=fel.RAMTestHashes(serial,mib);if e!=nil{out.err=e;return}}
 var code []byte;var e error;if useSD{code,e=usbtest.SDPayload()}else{code,e=usbtest.Payload()};if e!=nil{out.err=e;return}
 t,v,retry,e:=openFELSession(key)
 if e!=nil{out.err=e;out.retry=retry;return}
 defer t.Close()
 if e=t.SetTimeout(15000);e!=nil{out.err=e;return}
 // Read-only preflight of the vendor RTC FEL marker; restore the MMIO helper
 // before launching the terminal USB program. The native code checks again.
 out.retry=false
 m,e:=fel.NewMMIO(t,v);if e!=nil{out.err=e;return}
 flag,e:=m.Read32(0x01f00108)
 if e!=nil{out.err=e;return}
 out.rtc=flag;out.rtcKnown=true
 if flag!=0&&flag!=0x5aa5a55a{
  out.err=fmt.Errorf("RTC boot request already present")
  if closeErr:=m.Close();closeErr!=nil{out.err=fmt.Errorf("%v; FEL restore: %w",out.err,closeErr)}else{out.retry=true}
  return
 }
 p,e:=power.Open(m);if e==nil{e=p.CheckDRAMRail()};if e==nil&&useSD{e=p.CheckSDRail()}
 closeErr:=m.Close()
 if closeErr!=nil{out.err=fmt.Errorf("FEL restore: %w (previous: %v)",closeErr,e);return}
 out.retry=true
 if e!=nil{out.err=e;return}
 init,e:=usbtest.DRAMInit();if e!=nil{out.err=e;return}
 out.retry=false
 out.dram,e=fel.PrepareDRAM(t,v,init,mib);if e!=nil{out.err=e;return}
 if useSD{
  if e=t.SetTimeout(90000);e!=nil{out.err=e;return}
  m,e=fel.NewMMIO(t,v);if e!=nil{out.err=e;return}
  report,probeErr:=sd.PrepareMSC(m,!ro)
  closeErr=m.Close()
  if report.Capacity!=0{out.sdInfo=fmt.Sprintf("SD %s | CID %X | %d x 512",report.Product(),report.CID,report.Capacity/512)}
  if probeErr!=nil{
   out.err=probeErr
   if closeErr!=nil{out.err=fmt.Errorf("%v; FEL restore: %w",probeErr,closeErr);return}
   // A card-level probe failure is different from an interrupted USB
   // transaction. The exact controller registers and SRAM were restored.
   // Use a fresh VERSION response before allowing another operation.
   if failure,ok:=probeErr.(*sd.InitFailure);ok{out.noCard=sd.NoCardResponse(failure.Command,failure.Status,failure.RINT)}
   if sd.RecoverableMSCError(probeErr){
    if e=t.SetTimeout(3000);e==nil{var current fel.Version;current,e=fel.QueryVersion(t);if e==nil&&current==v&&current.Supported(){out.retry=true;return};if e==nil{e=fmt.Errorf("FEL version changed")}}
    out.err=fmt.Errorf("%v; FEL recheck: %w",probeErr,e)
   }
   return
  }
  if closeErr!=nil{out.err=closeErr;return}
  if report.IDMA==nil||!report.IDMA.Verified||report.IDMA.Handoff!=1||report.Capacity/512>=1<<32||len(report.Sectors)!=3{
   out.err=fmt.Errorf("SD handoff unconfirmed; reconnect");return
  }
  out.sdBlocks=uint32(report.Capacity/512)
  out.sdInfo+=fmt.Sprintf(" | %.2f GB\r\n50 MHz / 4-bit phase 3/3: PIO/IDMA reference and guards PASS | CRC32 LBA0 %08X | LBA16 %08X | LBA2048 %08X",float64(report.Capacity)/1e9,report.Sectors[0].CRC32,report.Sectors[1].CRC32,report.Sectors[2].CRC32)
  if e=t.SetTimeout(3000);e!=nil{out.err=e;return}
  out.sent,out.err=fel.LaunchSDMSC(t,v,code,serial,out.sdBlocks,report.RCA&0xffff0000,report.Sectors[0].CRC32,!ro,led)
  return
 }
 if e=t.SetTimeout(3000);e!=nil{out.err=e;return}
 out.sent,out.err=fel.LaunchUSBTest(t,v,code,serial,fill,mib,true,!ro,led)
 return
}
func handleUSBTest(){
 select{
 case ev:=<-usbTestEvents:
  usbTestActive=false;usbTestStarted=false;usbTestSession=ev.sent
  if ev.rtcKnown{
   if ev.rtc==0||ev.rtc==0x5aa5a55a{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key return eligible after MSC starts",ev.rtc))}else{usbTestLine(fmt.Sprintf("RTC GP2 0x%08X | Right-key return disabled: existing boot flag",ev.rtc))}
  }
  if ev.dram!=""{usbTestLine(ev.dram)}
  if ev.sdInfo!=""{usbTestLine(ev.sdInfo)};usbSessionBlocks=ev.sdBlocks
  if ev.sent{
   usbTestLine("EXECUTE sent; waiting for Windows USB enumeration")
   if ev.benchHash!=""{usbTestLine("Expected SHA-256 benchmark.bin: "+ev.benchHash);usbTestLine("Expected SHA-256 largefile.bin: "+ev.largeHash)}
  }
  if ev.err!=nil{usbTestLine(ev.err.Error())}
  switch mscLaunchDisposition(ev.sent,ev.retry){
  case "wait":
   beginHandoff(gadgetMSC,usbTestKey,usbTestPort,usbTestSerial)
   usbTestWait=time.Now().Add(2*time.Second)
   last=result{state:stateMSCWait};dirty=true
  case "retry":
   finishProtected(false,"")
   usbTestWait=time.Time{};usbTestNoCard=ev.noCard
   if ev.noCard{usbTestLine(tr("SD-карта не отвечает (CMD8). Проверьте карту.","SD card did not respond (CMD8). Check the card."))}
   usbTestLine(tr("Mass Storage не запускался; допустима повторная проверка FEL.","Mass Storage was not launched; FEL may be checked again."))
   usbTestFailure=tr("Mass Storage не запущен. После подтверждения FEL можно повторить попытку или выбрать другой носитель.","Mass Storage was not launched. After FEL is verified, retry or select another medium.")
   if ev.err!=nil{usbTestFailure+="\r\n"+ev.err.Error()}
   last=result{};dirty=true
  default:
   usbTestWait=time.Time{};usbTestBlocked=true
   reason:="MSC preparation/dispatch unconfirmed";if ev.err!=nil{reason=ev.err.Error()}
   finishProtected(true,reason)
   usbTestLine(tr("Запуск не подтверждён. Переподключите кубик перед дальнейшими операциями.","Launch not confirmed. Reconnect before further operations."))
   detail:="";if ev.err!=nil{detail=ev.err.Error()}
   usbTestFailure=tr("Не удалось запустить Mass Storage. Переподключите кубик перед дальнейшими операциями.","Mass Storage launch failed. Reconnect the projector before further operations.")
   last=result{state:stateBlocked,key:usbTestKey,port:usbTestPort,detail:detail,driver:"WinUSB"};dirty=true
  }
  generation++;render()
  if !busy{startScan(false)}
 default:
 }
}
func mscLaunchDisposition(sent,retry bool)string{
 if sent{return "wait"};if retry{return "retry"};return "blocked"
}
func displaySDMedium()bool{if usbTestActive||usbTestSession{return usbSessionSD};return usbUseSD}
func renderUSBTest(){
 visible("usbtestlog",page==5)
 for _,n:=range []string{"ramradio","sdradio","ramro"}{visible(n,page==5)}
 for _,n:=range []string{"ramsize","ramfill","ramlabel"}{visible(n,page==5&&!displaySDMedium())}
 if page==5{
  text("ramradio",tr("RAM-диск","RAM disk"));text("sdradio",tr("SD-карта","SD card"))
  text("ramlabel",tr("Размер:","Size:"));text("ramfill",tr("Заполнять данными","Populate with data"));text("ramro",tr("Только чтение","Read-only"))
  idle:=canUseFEL()&&!usbTestSession
  useSD:=displaySDMedium()
  enabled("ramradio",idle);enabled("sdradio",idle);enabled("ramsize",idle&&!useSD);enabled("ramro",idle)
  enabled("ramfill",idle&&!useSD);enabled("ramlabel",!useSD)
  send.Call(controls["ramradio"],0xf1,boolCheck(!useSD),0);send.Call(controls["sdradio"],0xf1,boolCheck(useSD),0)
  send.Call(controls["ramfill"],0xf1,boolCheck(usbFill&&!useSD),0)
  ro:=usbReadOnly;if usbTestActive||usbTestSession{ro=usbSessionReadOnly};send.Call(controls["ramro"],0xf1,boolCheck(ro),0)

 }
 if page==5{
  log:=strings.Join(usbTestLines,"\r\n")
  if log!=usbTestRendered{text("usbtestlog",log);usbTestRendered=log}
 }
}

func boolCheck(b bool)uintptr{if b{return 1};return 0}

// Startup scans must recognize an independently running disk, and the wizard
// must leave the MSC tool once a running disk disappears or FEL returns.
func mscReturnToStart(session,seen bool,state connectionState)bool{
 if !session{return false}
 if state==stateReady||state==stateMSCEjected{return true}
 return seen&&state==stateMSCLost
}
func updateMSCPage(r result){
 if r.state==stateReady&&!recoveryBlocked{
  if usbTestBlocked{usbTestBlocked=false;usbTestFailure="";usbTestNoCard=false}
  if usbTestSession{usbTestSession=false;usbTestSeen=false;usbTestSerial="";usbReadOnly=true;if page==5{page=1}}
  return
 }
 if !usbTestSession||mscEjectWaiting{return}
 if r.state==stateMSC||r.state==stateMSCParent||r.state==stateMSCParentTimeout{usbTestSeen=true}
 if page==5&&mscReturnToStart(usbTestSession,usbTestSeen,r.state){page=1}
}
func selectRAMSize(){
 if page!=5||usbUseSD||usbTestSession||!canUseFEL(){return}
 i,_,_:=send.Call(controls["ramsize"],0x147,0,0) // CB_GETCURSEL
 sizes:=fel.RAMSizes();if i<uintptr(len(sizes)){usbMiB=sizes[i];render()}
}

func selectUSBMedium(useSD bool){
 if page!=5||usbTestSession||!canUseFEL(){return}
 if usbUseSD!=useSD{usbReadOnly=true;usbTestFailure="";usbTestNoCard=false;usbTestBlocked=false};usbUseSD=useSD;render()
}
