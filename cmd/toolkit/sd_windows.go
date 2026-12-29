package main

import (
 "fmt"
 "strings"
 "time"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/sd"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/usbtest"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

type sdEvent struct{
 report sd.Result
 err error
 blocked bool
 started,finished time.Time
 dram string
}
var(
 sdActive,sdStarted bool
 sdKey string
 sdGeneration uint64
 sdEvents=make(chan sdEvent,1)
 sdLast *sdEvent
 lastSDLog string
)
func operationActive()bool{return powerKind!=""||sdActive||usbTestActive||bulkActive||mscEjectActive}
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
 if e=t.SetTimeout(90000);e!=nil{out.err=e;return}
 // Do not touch MMC2 until the existing, hardware-tested DRAM preflight
 // has succeeded. Restore the first MMIO helper before PrepareDRAM.
 m,e:=fel.NewMMIO(t,v)
 if e!=nil{out.err=e;out.blocked=true;return}
 p,e:=power.Open(m);if e==nil{e=p.CheckSDRail()};if e==nil{e=p.CheckDRAMRail()}
 closeErr:=m.Close()
 if closeErr!=nil{out.err=closeErr;out.blocked=true;return}
 if e!=nil{out.err=e;return}
 init,e:=usbtest.DRAMInit();if e!=nil{out.err=e;return}
 out.dram,e=fel.PrepareDRAM(t,v,init,128);if e!=nil{out.err=e;out.blocked=true;return}
 m,e=fel.NewMMIO(t,v);if e!=nil{out.err=e;out.blocked=true;return}
 defer func(){if e:=m.Close();e!=nil{out.blocked=true;out.err=fmt.Errorf("FEL restore: %w (previous result: %v)",e,out.err)}}()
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
 if sdActive{return tr("Читаем параметры карты, проверяем загрузчик и MMC2 IDMA 50 МГц…\r\nНе отключайте USB. Операция выполняется только на чтение.","Reading card information, checking bootloader and MMC2 IDMA at 50 MHz…\r\nDo not unplug USB. This is a read-only operation.")}
 if sdLast==nil{return tr("Проверка SDHC/SDXC: информация, три сектора, boot0, многоблочное чтение IDMA 50 МГц.\r\nСодержимое карты и настройки PMIC не меняются.","SDHC/SDXC test: card information, three sectors, boot0, multiblock IDMA read at 50 MHz.\r\nCard contents and PMIC settings are unchanged.")}
 r:=sdLast.report
 if sdLast.err!=nil{return tr("Ошибка диагностики. Подробности в журнале ниже.","Diagnostic error. See the journal below.")}
 if sd.NoCardResponse(r.Command,r.Status,r.RINT){return tr("SD-карта не отвечает. Проверьте наличие карты. FEL работает; можно повторить проверку.","SD card did not respond. Check the card. FEL is available; retry the test.")}
 if r.Status!=0{return fmt.Sprintf(tr("Проверка прервана: CMD%d. Прочитано секторов: %d / 3.","Test stopped: CMD%d. Sectors read: %d / 3."),r.Command,len(r.Sectors))}
 summary:=fmt.Sprintf(tr("%s · %.2f ГБ · %d / 3 тестовых секторов","%s · %.2f GB · %d / 3 test sectors"),r.Product(),float64(r.Capacity)/1e9,len(r.Sectors))
 if r.ExtraFailure!=nil||r.SpeedMismatch||r.Boot.Checked&&!r.Boot.Valid||r.IDMA!=nil&&r.IDMA.Status!=0{return summary+"\r\n"+tr("Расширенная проверка завершилась с предупреждением.","Extended test completed with a warning.")}
 if x:=r.IDMA;x!=nil&&x.Verified{return summary+"\r\n"+fmt.Sprintf(tr("MMC2 IDMA 50 МГц: %.2f / %.2f МБ/с · данные совпадают","MMC2 IDMA 50 MHz: %.2f / %.2f MB/s · data matches"),x.Rate(x.Ticks1),x.Rate(x.Ticks2))}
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
 case 21:return tr("Не подтверждён профиль MMC2/DRAM","MMC2/DRAM preflight not confirmed")
 case 22:return tr("Ошибка настройки тактирования","Clock configuration failed")
 case 23:return tr("Ошибка команды или тайм-аут","Command error or timeout")
 case 24:return tr("Ошибка R1 или карта не готова","R1 error or card not ready")
 case 25:return tr("Тайм-аут PIO","PIO timeout")
 case 26:return tr("Ошибка данных контроллера","Controller data error")
 case 27:return tr("Ошибка IDMA или тайм-аут","IDMA error or timeout")
 case 28:return tr("Не подтверждены дескрипторы IDMA","IDMA descriptors not confirmed")
 case 29:return tr("Несовпадение данных или защитной области","Data or guard mismatch")
 case 30:return tr("SD High Speed не подтверждён","SD High Speed not confirmed")
 case 31:return tr("Не подтверждено восстановление","Recovery not confirmed")
 case 32:return tr("Не найдена рабочая фаза 50 МГц","No working 50 MHz phase")
 }
 return tr("Неизвестный результат","Unknown result")
}
func formatSDLog()string{
 if sdLast==nil{return ""}
 e:=sdLast;r:=e.report
 var b strings.Builder
 fmt.Fprintf(&b,"%s — %s | %.1f s\r\n",e.started.Format("15:04:05"),e.finished.Format("15:04:05"),e.finished.Sub(e.started).Seconds())
 if e.dram!=""{fmt.Fprintf(&b,"%s\r\n",e.dram)}
 if e.err!=nil{
  fmt.Fprintf(&b,"%s: %v\r\n",tr("Ошибка","Error"),e.err)
  if e.blocked{b.WriteString(tr("Переподключите кубик перед дальнейшими операциями.\r\n","Reconnect the projector before further operations.\r\n"))}
 }
 if e.err==nil||r.Command!=0||r.Attempts!=0||len(r.Sectors)>0{
  fmt.Fprintf(&b,tr("Базовая проверка: %s\r\n","Basic test: %s\r\n")+"CMD%d | Status %d | RINT 0x%08X\r\nCMD8: 0x%08X | OCR query: 0x%08X\r\nOCR: 0x%08X | ACMD41: %d\r\n",sdStatus(r.Status),r.Command,r.Status,r.RINT,r.R7,r.OCRQuery,r.OCR,r.Attempts)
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
 if e.err==nil&&sd.NoCardResponse(r.Command,r.Status,r.RINT){b.WriteString(tr("SD-карта не отвечает (CMD8). FEL остаётся доступен.\r\n","SD card did not respond (CMD8). FEL remains available.\r\n"))}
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

func formatExtended(b *strings.Builder,r sd.Result){
 line:=func(ru,en string,args ...any){fmt.Fprintf(b,tr(ru,en)+"\r\n",args...)}
 if r.Boot.Present{
  line("\r\nЗагрузчик boot0 (LBA 16)","\r\nBootloader boot0 (LBA 16)")
  line("eGON.BT0 | длина %d байт | сохранённая сумма %08X","eGON.BT0 | length %d bytes | stored sum %08X",r.Boot.Length,r.Boot.Stored)
  if r.Boot.Checked{
   check:=tr("НЕ СОВПАДАЕТ","MISMATCH");if r.Boot.Valid{check=tr("совпадает","matches")}
   line("Вычисленная сумма: %08X — %s","Calculated sum: %08X — %s",r.Boot.Calculated,check)
  }else{line("Сумма не проверена (длина вне безопасного диапазона или прерван тест).","Checksum not checked (length outside safe range or test stopped).")}
 }else if len(r.Sectors)>=2{line("eGON.BT0 на LBA 16 не найден.","eGON.BT0 not found at LBA 16.")}
 if x:=r.IDMA;x!=nil{
  line("\r\nMMC2 IDMA — SD High Speed 50 МГц / 4 бита","\r\nMMC2 IDMA — SD High Speed 50 MHz / 4 bits")
  line("PLL %08X | CCU %08X | WIDTH reg %d | HS %d","PLL %08X | CCU %08X | WIDTH reg %d | HS %d",x.PLL,x.Clock,x.Width,x.HS)
  line("SD High Speed SDR: номинальный предел 25 МБ/с; UHS 1,8 В не тестируется.","SD High Speed SDR: nominal ceiling 25 MB/s; 1.8 V UHS is not tested.")
  line("CMD6 CHECK: %X","CMD6 CHECK: %X",x.Check)
  line("CMD6 SWITCH: %X","CMD6 SWITCH: %X",x.Switch)
  line("Эталон: CMD17 PIO, 128 КиБ, 24 МГц; CRC32 LBA0 %08X","Reference: CMD17 PIO, 128 KiB, 24 MHz; CRC32 LBA0 %08X",x.RefCRC)
  line("Фиксированные фазы: выборка 3 / выход 3 (128 КиБ CMD18 IDMA); без перебора.","Fixed phases: sample 3 / output 3 (128 KiB CMD18 IDMA); no scan.")
  for i,t:=range x.Trials{if t.Clock!=0{line("  Sample %d | CCU %08X | status %d | RINT %08X | IDST %08X | R1 %08X | DES %08X","  Sample %d | CCU %08X | status %d | RINT %08X | IDST %08X | R1 %08X | DES %08X",i,t.Clock,t.Status,t.RINT,t.IDST,t.R1,t.Descriptor)}}
  line("Проверка фазы: %d/1 | маска успеха %02X","Phase check: %d/1 | success mask %02X",x.Tries,x.Mask)
  line("Прочитано: проход 1 — %d/16 МиБ | проход 2 — %d/16 МиБ","Read: pass 1 — %d/16 MiB | pass 2 — %d/16 MiB",x.Done1/1048576,x.Done2/1048576)
  if x.Status!=0&&(x.Stage==7||x.Stage==8){line("Сбой на проходе %d, LBA %d (начало порции 1 МиБ).","Failure in pass %d, LBA %d (start of 1 MiB chunk).",x.Stage-6,x.FailLBA)}
  if x.Verified{
   line("Выбрана фаза %d. CMD18, блоки по 1 МиБ, LBA 0, два прохода по 16 МиБ:","Selected phase %d. CMD18, 1 MiB chunks, LBA 0, two 16 MiB passes:",x.Phase)
   line("  1: %.3f с | %.2f МБ/с","  1: %.3f s | %.2f MB/s",float64(x.Ticks1)/24e6,x.Rate(x.Ticks1))
   line("  2: %.3f с | %.2f МБ/с","  2: %.3f s | %.2f MB/s",float64(x.Ticks2)/24e6,x.Rate(x.Ticks2))
   line("PASS: сравнение всех байтов двух буферов, эталона PIO и защитных областей.","PASS: whole-buffer comparison, PIO reference and guard regions.")
   line("CRC32 16 МиБ: %08X | LBA0 %08X | LBA16 %08X | LBA2048 %08X","CRC32 16 MiB: %08X | LBA0 %08X | LBA16 %08X | LBA2048 %08X",x.CRC,x.CRC0,x.CRC16,x.CRC2048)
   line("Нативное время 24 МГц: включая запуск/завершение CMD18, без USB и проверки данных.","Native 24 MHz timer: includes CMD18 setup/completion, excludes USB and data verification.")
  }else if r.SpeedMismatch{line("ОШИБКА: CRC32 тестовых секторов не совпадает. Скорость не подтверждена.","ERROR: sample-sector CRC32 mismatch. Speed unverified.")}
  line("Итог IDMA: stage %d | status %d | CMD%d | RINT %08X | IDST %08X | R1 %08X | DES %08X | cleanup %d","IDMA result: stage %d | status %d | CMD%d | RINT %08X | IDST %08X | R1 %08X | DES %08X | cleanup %d",x.Stage,x.Status,x.LastCmd,x.RINT,x.IDST,x.R1,x.Descriptor,x.Cleanup)
  if x.Status!=0{line("Причина: %s","Reason: %s",sdStatus(x.Status))}
  recovery:=tr("не начато","not started")
  switch x.Recovery{
  case 1:recovery=tr("остановка DMA/FIFO","DMA/FIFO shutdown")
  case 2:recovery=tr("переход на 24 МГц","switch to 24 MHz")
  case 3:recovery="CMD13"
  case 4:recovery="CMD12"
  case 5:recovery=tr("ожидание TRAN/READY","waiting for TRAN/READY")
  case 6:recovery=tr("подтверждено (24 МГц, TRAN/READY)","confirmed (24 MHz, TRAN/READY)")
  }
  line("Восстановление: %s | CCU %08X | CMD%d | RINT %08X | R1 %08X | STATUS %08X","Recovery: %s | CCU %08X | CMD%d | RINT %08X | R1 %08X | STATUS %08X",recovery,x.RecClock,x.RecCmd,x.RecIRQ,x.RecR1,x.RecStatus)
 }else if r.ExtraFailure==nil&&r.Status==0{line("50 МГц IDMA пропущен: требуется поддержка 4-битной шины и SD High Speed.","50 MHz IDMA skipped: requires 4-bit bus and SD High Speed support.")}
 if f:=r.ExtraFailure;f!=nil{
  stage:=f.Stage
  switch stage{case "registers":stage=tr("регистры","registers");case "boot0":stage=tr("boot0","boot0");case "bus width":stage=tr("ширина шины","bus width");case "benchmark":stage=tr("скорость чтения","read speed")}
  line("\r\nРасширенный тест остановлен (%s): %s","\r\nExtended test stopped (%s): %s",stage,sdStatus(f.Status))
  line("CMD%d | Status %d | R1 %08X | IRQ %08X | blocks %d","CMD%d | Status %d | R1 %08X | IRQ %08X | blocks %d",f.Command,f.Status,f.Response,f.IRQ,f.Blocks)
 }
 if r.Boot.Checked&&!r.Boot.Valid||r.SpeedMismatch||r.ExtraFailure!=nil||r.IDMA!=nil&&r.IDMA.Status!=0{line("Результат не доказывает физическую неисправность SD.","This result does not prove a physical SD failure.")}
}
