package main

import (
 "fmt"
 "strings"
 "time"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/sd"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

type sdEvent struct{
 report sd.Result
 err error
 blocked bool
 started,finished time.Time
}
var(
 sdActive,sdStarted bool
 sdKey string
 sdGeneration uint64
 sdEvents=make(chan sdEvent,1)
 sdLast *sdEvent
 lastSDLog string
)
func operationActive()bool{return powerKind!=""||sdActive||mscActive}
func queueSD(){
 if page!=4||dirty||last.state!="ready"||operationActive(){return}
 sdActive=true;sdStarted=false;sdLast=nil;lastSDLog=""
 sdKey=last.key;sdGeneration=generation
 render();maybeStartSD()
}
func maybeStartSD(){
 if !sdActive||sdStarted||busy{return}
 if dirty||page!=4||generation!=sdGeneration||last.state!="ready"||last.key!=sdKey{
  sdActive=false;render();return
 }
 sdStarted=true
 key:=sdKey
 go func(){sdEvents<-runSD(key)}()
}
func runSD(key string)(out sdEvent){
 out.started=time.Now()
 defer func(){out.finished=time.Now()}()
 inv,e:=winusb.Scan();if e!=nil{out.err=e;return}
 if len(inv.FEL)!=1||felKey(inv.FEL[0])!=key{out.err=fmt.Errorf("FEL device changed; reconnect and try again");return}
 t,e:=winusb.OpenExclusive(inv.FEL[0]);if e!=nil{out.err=e;return}
 defer t.Close()
 v,e:=fel.QueryVersion(t)
 if e!=nil{out.err=e;out.blocked=true;return}
 if !v.Supported(){out.err=fmt.Errorf("unsupported SoC or FEL protocol");return}
 m,e:=fel.NewMMIO(t,v)
 if e!=nil{out.err=e;out.blocked=true;return}
 defer func(){if e:=m.Close();e!=nil{out.blocked=true;out.err=fmt.Errorf("FEL restore: %w (previous result: %v)",e,out.err)}}()
 p,e:=power.Open(m);if e!=nil{out.err=e;return}
 if e=p.CheckSDRail();e!=nil{out.err=e;return}
 if e=t.SetTimeout(30000);e!=nil{out.err=e;return}
 out.report,out.err=sd.Probe(m)
 if out.err!=nil{out.blocked=true}
 // Restore normal short USB timeouts after the bounded native helper.
 if !out.blocked{if e=t.SetTimeout(1500);e!=nil{out.err=e;out.blocked=true}}
 return
}
func handleSDEvents(){
 select{
 case ev:=<-sdEvents:
  sdActive=false;sdStarted=false;sdLast=&ev
  if ev.blocked&&generation==sdGeneration{
   detail:="";if ev.err!=nil{detail=ev.err.Error()}
   last=result{state:"error",key:sdKey,detail:detail};lastError=sdKey;dirty=false
  }
  if generation!=sdGeneration{page=1}
  render()
 default:
 }
}
func sdBody()string{
 if sdActive{return tr("Читаем параметры карты, проверяем загрузчик и скорость…\r\nНе отключайте USB. Операция выполняется только на чтение.","Reading card information, checking bootloader and speed…\r\nDo not unplug USB. This is a read-only operation.")}
 if sdLast==nil{return tr("Проверка SDHC/SDXC: информация, три сектора, boot0, скорость чтения.\r\nСодержимое карты и настройки PMIC не меняются.","SDHC/SDXC test: card information, three sectors, boot0, read speed.\r\nCard contents and PMIC settings are unchanged.")}
 r:=sdLast.report
 if sdLast.err!=nil{return tr("Ошибка диагностики. Подробности в журнале ниже.","Diagnostic error. See the journal below.")}
 if r.Status!=0{return fmt.Sprintf(tr("Проверка прервана: CMD%d. Прочитано секторов: %d / 3.","Test stopped: CMD%d. Sectors read: %d / 3."),r.Command,len(r.Sectors))}
 summary:=fmt.Sprintf(tr("%s · %.2f ГБ · %d / 3 тестовых секторов","%s · %.2f GB · %d / 3 test sectors"),r.Product(),float64(r.Capacity)/1e9,len(r.Sectors))
 if r.ExtraFailure!=nil||r.SpeedMismatch||r.Boot.Checked&&!r.Boot.Valid{return summary+"\r\n"+tr("Расширенная проверка завершилась с предупреждением.","Extended test completed with a warning.")}
 var best float64
 for _,speed:=range r.Speeds{if speed.KBps()>best{best=speed.KBps()}}
 if best>0{return summary+"\r\n"+fmt.Sprintf(tr("Максимальная измеренная скорость чтения: %.2f МБ/с","Maximum measured read speed: %.2f MB/s"),best/1000)}
 return summary+"\r\n"+tr("Это выборочная проверка.","This is a sample check.")
}
func sdStatus(code uint32)string{
 switch code{
 case 0:return tr("Успешно","Success")
 case 1:return tr("Карта не вышла из BUSY (ACMD41)","Card remained BUSY (ACMD41)")
 case 2:return tr("Истёк тайм-аут команды","Command timed out")
 case 3:return tr("Ошибка прерывания контроллера","Controller IRQ error")
 case 4:return tr("Некорректный ответ CMD8","Invalid CMD8 echo")
 case 5:return tr("Карта не подтвердила APP_CMD","Card did not acknowledge APP_CMD")
 case 6:return tr("Несовместимый диапазон напряжений OCR","Incompatible OCR voltage range")
 case 7:return tr("Карта не поддерживает SDHC/SDXC CSD v2","Card does not support SDHC/SDXC CSD v2")
 case 8:return tr("Некорректный RCA","Invalid RCA")
 case 9:return tr("Карта осталась BUSY после выбора","Card remained BUSY after selection")
 case 10:return tr("Ошибка статуса R1","R1 status error")
 case 11:return tr("Тайм-аут FIFO при чтении","FIFO read timeout")
 case 12:return tr("Тайм-аут завершения передачи","Data completion timeout")
 case 13:return tr("Ошибка IRQ при передаче данных","Data IRQ error")
 case 14:return tr("Некорректные параметры чтения","Invalid read parameters")
 }
 return tr("Неизвестный результат","Unknown result")
}
func formatSDLog()string{
 if sdLast==nil{return ""}
 e:=sdLast;r:=e.report
 var b strings.Builder
 fmt.Fprintf(&b,"%s — %s | %.1f s\r\n",e.started.Format("15:04:05"),e.finished.Format("15:04:05"),e.finished.Sub(e.started).Seconds())
 if e.err!=nil{
  fmt.Fprintf(&b,"%s: %v\r\n",tr("Ошибка","Error"),e.err)
  if e.blocked{b.WriteString(tr("Переподключите кубик перед дальнейшими операциями.\r\n","Reconnect the projector before further operations.\r\n"))}
 }
 if e.err==nil||r.Command!=0||r.Attempts!=0||len(r.Sectors)>0{
  fmt.Fprintf(&b,"%s\r\nCMD%d | Status %d | RINT 0x%08X\r\nCMD8: 0x%08X | OCR query: 0x%08X\r\nOCR: 0x%08X | ACMD41: %d\r\n",sdStatus(r.Status),r.Command,r.Status,r.RINT,r.R7,r.OCRQuery,r.OCR,r.Attempts)
  formatCardDetails(&b,r)
  for _,s:=range r.Sectors{
   fmt.Fprintf(&b,tr("LBA %d: 512 байт, CRC32 %08X","LBA %d: 512 bytes, CRC32 %08X"),s.LBA,s.CRC32)
   if s.LBA==0&&s.MBR{b.WriteString(" | 55AA")}
   if s.LBA==16&&s.BootMagic{b.WriteString(" | eGON.BT0")}
   b.WriteString("\r\n")
  }
  formatExtended(&b,r)
  if r.Status!=0&&r.Command==17{fmt.Fprintf(&b,tr("LBA %d: получено %d/512 байт, не подтверждено\r\n","LBA %d: received %d/512 bytes, not verified\r\n"),r.LastLBA,r.Received)}
 }
 if e.err==nil&&r.Status!=0{b.WriteString(tr("Ошибка не доказывает физическую неисправность SD.\r\n","This error does not prove a physical SD failure.\r\n"))}
 b.WriteString(tr("Команды записи на SD не отправлялись.","No SD write commands were sent."))
 return b.String()
}

func formatCardDetails(b *strings.Builder,r sd.Result){
 line:=func(ru,en string,args ...any){fmt.Fprintf(b,tr(ru,en)+"\r\n",args...)}
 line("\r\nИнформация о карте","\r\nCard information")
 if r.CID!=[16]byte{}{
  line("CID: %X","CID: %X",r.CID)
  line("Модель: %s | MID: 0x%02X | OEM: %s","Product: %s | MID: 0x%02X | OEM: %s",r.Product(),r.CID[0],r.OEM())
  line("Ревизия: %d.%d | Серийный номер: %08X","Revision: %d.%d | Serial number: %08X",r.CID[8]>>4,r.CID[8]&15,r.CardSerial())
  y,m:=r.CardDate();if m>=1&&m<=12{line("Дата выпуска: %04d-%02d","Manufacture date: %04d-%02d",y,m)}
 }
 if r.Capacity>0{
  line("Тип: %s | LBA: %d | Сектор: 512 байт","Type: %s | LBA count: %d | Sector: 512 bytes",r.CapacityType(),r.Capacity/512)
  line("Ёмкость по CSD: %d байт (%.2f ГБ / %.2f ГиБ)","CSD capacity: %d bytes (%.2f GB / %.2f GiB)",r.Capacity,float64(r.Capacity)/1e9,float64(r.Capacity)/(1024*1024*1024))
  line("CSD: %X","CSD: %X",r.CSD)
  line("RCA: 0x%04X | CCC: 0x%03X","RCA: 0x%04X | CCC: 0x%03X",r.RCA>>16,sd.Bits(r.CSD[:],95,84))
  if hz:=r.TransferHz();hz>0{line("Частота TRAN_SPEED по CSD: %.1f МГц","CSD TRAN_SPEED: %.1f MHz",float64(hz)/1e6)}
  line("Защита записи CSD: постоянная=%d, временная=%d","CSD write protection: permanent=%d, temporary=%d",sd.Bits(r.CSD[:],13,13),sd.Bits(r.CSD[:],12,12))
  line("ERASE_BLK_EN: %d | SECTOR_SIZE: %d","ERASE_BLK_EN: %d | SECTOR_SIZE: %d",sd.Bits(r.CSD[:],46,46),sd.Bits(r.CSD[:],45,39))
 }
 d:=r.Details
 if d.StatusValid{
  line("Card Status (CMD13): 0x%08X | READY_FOR_DATA: %d | STATE: %d","Card Status (CMD13): 0x%08X | READY_FOR_DATA: %d | STATE: %d",d.Status,(d.Status>>8)&1,(d.Status>>9)&15)
 }
 if d.SCRValid{
  line("SCR: %X","SCR: %X",d.SCR)
  line("SCR_STRUCTURE: %d | SD_SPEC: %d | SD_SPEC3: %d | SD_SPEC4: %d | SD_SPECX: %d","SCR_STRUCTURE: %d | SD_SPEC: %d | SD_SPEC3: %d | SD_SPEC4: %d | SD_SPECX: %d",sd.Bits(d.SCR[:],63,60),sd.Bits(d.SCR[:],59,56),sd.Bits(d.SCR[:],47,47),sd.Bits(d.SCR[:],42,42),sd.Bits(d.SCR[:],41,38))
  line("Поддержка шины: 1 бит=%d, 4 бита=%d | CMD_SUPPORT: 0x%X","Bus support: 1-bit=%d, 4-bit=%d | CMD_SUPPORT: 0x%X",sd.Bits(d.SCR[:],48,48),sd.Bits(d.SCR[:],50,50),sd.Bits(d.SCR[:],35,32))
 }
 if d.SSRValid{
  line("SD Status (ACMD13): %X","SD Status (ACMD13): %X",d.SSR)
  class:=sd.Bits(d.SSR[:],447,440)
  label:=fmt.Sprintf("code %d",class)
  if class<=4{label=fmt.Sprintf("C%d",[]int{0,2,4,6,10}[class])}
  line("Класс скорости: %s | UHS grade: %d | Video class: %d | App class: %d","Speed class: %s | UHS grade: %d | Video class: %d | App class: %d",label,sd.Bits(d.SSR[:],399,396),sd.Bits(d.SSR[:],391,384),sd.Bits(d.SSR[:],339,336))
  line("AU_SIZE: %d | UHS_AU_SIZE: %d | ERASE_SIZE: %d","AU_SIZE: %d | UHS_AU_SIZE: %d | ERASE_SIZE: %d",sd.Bits(d.SSR[:],431,428),sd.Bits(d.SSR[:],395,392),sd.Bits(d.SSR[:],423,408))
 }
 line("\r\nТестовые секторы","\r\nTest sectors")
}

func formatBusMode(m sd.BusMode)string{
 state:=tr("не подтверждён чтением","not verified by read")
 if m.Verified{state=tr("подтверждён чтением","verified by read")}
 mode:=fmt.Sprintf(tr("%.3f МГц / %d бит — %s | CCU %08X | CLKCR %08X | WIDTH %08X","%.3f MHz / %d bit — %s | CCU %08X | CLKCR %08X | WIDTH %08X"),float64(m.Hz)/1e6,m.Width,state,m.CCU,m.CLKCR,m.WidthReg)
 if m.PLL!=0{mode+=fmt.Sprintf(" | PLL %08X",m.PLL)}
 return mode
}
func formatExtended(b *strings.Builder,r sd.Result){
 line:=func(ru,en string,args ...any){fmt.Fprintf(b,tr(ru,en)+"\r\n",args...)}
 if r.StartMode.Hz!=0{
  line("\r\nРежим MMC2 (фактические регистры)","\r\nMMC2 mode (actual register readback)")
  line("Начальный: %s","Initial: %s",formatBusMode(r.StartMode))
  if r.EndMode.Hz!=0{line("Последний измеренный: %s","Last measured: %s",formatBusMode(r.EndMode))}
  switch r.PLLStatus{
  case "locked":line("PLL_PERIPH 600 МГц: захват подтверждён; доступны 25/50 МГц.","PLL_PERIPH 600 MHz: lock confirmed; 25/50 MHz available.")
  case "not-600mhz":line("PLL_PERIPH не настроен на 600 МГц: 25/50 МГц пропущены, PLL не перенастраивался.","PLL_PERIPH is not configured for 600 MHz: 25/50 MHz skipped; PLL was not retuned.")
  case "unlocked":line("PLL_PERIPH: нет подтверждения захвата; 25/50 МГц пропущены.","PLL_PERIPH: lock not confirmed; 25/50 MHz skipped.")
  }
  switch r.HighSpeedStatus{
  case "selected":line("CMD6: карта подтвердила SD High Speed (SDR, до 50 МГц).","CMD6: card confirmed SD High Speed (SDR, up to 50 MHz).")
  case "no-cmd6":line("CMD6 не заявлен в CSD/SCR; High Speed пропущен.","CMD6 not advertised in CSD/SCR; High Speed skipped.")
  case "unsupported":line("CMD6: High Speed не поддерживается картой.","CMD6: High Speed unsupported by card.")
  case "busy":line("CMD6: функция High Speed занята; переключение пропущено.","CMD6: High Speed function busy; switch skipped.")
  case "not-selected":line("CMD6: High Speed не подтверждён; повышенная частота не используется.","CMD6: High Speed not confirmed; higher clock not used.")
  }
  if r.SwitchCheckValid{line("CMD6 CHECK: %X","CMD6 CHECK: %X",r.SwitchCheck)}
  if r.SwitchResultValid{line("CMD6 SWITCH: %X","CMD6 SWITCH: %X",r.SwitchResult)}
  line("UHS (1,8 В), DDR и 8-битный eMMC не тестируются.","UHS (1.8 V), DDR and 8-bit eMMC are not tested.")
  line("Диагностика временно настраивает MMC2, затем восстанавливает его регистры. Это не режим Android.","Diagnostics configure MMC2 temporarily and then restore its registers. This is not Android's operating mode.")
 }
 if r.Boot.Present{
  line("\r\nЗагрузчик boot0 (LBA 16)","\r\nBootloader boot0 (LBA 16)")
  line("eGON.BT0 | длина %d байт | сохранённая сумма %08X","eGON.BT0 | length %d bytes | stored sum %08X",r.Boot.Length,r.Boot.Stored)
  if r.Boot.Checked{
   check:=tr("НЕ СОВПАДАЕТ","MISMATCH");if r.Boot.Valid{check=tr("совпадает","matches")}
   line("Вычисленная сумма: %08X — %s","Calculated sum: %08X — %s",r.Boot.Calculated,check)
  }else{line("Сумма не проверена (длина вне безопасного диапазона или прерван тест).","Checksum not checked (length outside safe range or test stopped).")}
 }else if len(r.Sectors)>=2{line("eGON.BT0 на LBA 16 не найден.","eGON.BT0 not found at LBA 16.")}
 if len(r.Speeds)>0{
  line("\r\nСкорость чтения (CMD17, PIO, начиная с LBA 0)","\r\nRead speed (CMD17, PIO, starting at LBA 0)")
  for _,s:=range r.Speeds{
   timing:="Default Speed";if s.HighSpeed{timing="High Speed"}
   line("%s | %.3f МГц | %d бит | %d КиБ | %.3f с | %.1f КБ/с (%.3f МБ/с) | SUM %08X | CRC32 LBA 0: %08X","%s | %.3f MHz | %d bit | %d KiB | %.3f s | %.1f KB/s (%.3f MB/s) | SUM %08X | CRC32 LBA 0: %08X",timing,float64(s.Hz)/1e6,s.Width,s.Bytes/1024,s.Elapsed.Seconds(),s.KBps(),s.KBps()/1000,s.Sum,s.FirstCRC)
   line("  %s","  %s",formatBusMode(s.Mode))
  }
  line("Неподдерживаемые режимы пропускаются; при ошибке дальнейшие тесты прекращаются.","Unsupported modes are skipped; on error further tests stop.")
  line("Время от FEL EXEC до получения подтверждённого результата; включает обмен USB, без передачи всего массива в ПК.","Time from FEL EXEC to verified completion; includes USB overhead, without transferring the full data array to PC.")
  if r.SpeedMismatch{line("ВНИМАНИЕ: суммы одинаковых диапазонов при разных частотах различаются.","WARNING: sums differ for the same range at different clock rates.")}
 }
 if f:=r.ExtraFailure;f!=nil{
  stage:=f.Stage
  switch stage{case "registers":stage=tr("регистры","registers");case "boot0":stage=tr("boot0","boot0");case "bus width":stage=tr("ширина шины","bus width");case "benchmark":stage=tr("скорость чтения","read speed")}
  line("\r\nРасширенный тест остановлен (%s): %s","\r\nExtended test stopped (%s): %s",stage,sdStatus(f.Status))
  line("CMD%d | Status %d | R1 %08X | IRQ %08X | blocks %d","CMD%d | Status %d | R1 %08X | IRQ %08X | blocks %d",f.Command,f.Status,f.Response,f.IRQ,f.Blocks)
 }
 if r.Boot.Checked&&!r.Boot.Valid||r.SpeedMismatch||r.ExtraFailure!=nil{line("Результат не доказывает физическую неисправность SD.","This result does not prove a physical SD failure.")}
}
