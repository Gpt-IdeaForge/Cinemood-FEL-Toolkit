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
func operationActive()bool{return powerKind!=""||sdActive}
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
 if sdActive{return tr("Проверяем питание, инициализируем SD и читаем три сектора…\r\nНе отключайте USB. Операция выполняется только на чтение.","Checking power, initializing SD and reading three sectors…\r\nDo not unplug USB. This is a read-only operation.")}
 if sdLast==nil{return tr("Проверка SDHC/SDXC: CID, CSD, ёмкость, чтение LBA 0, 16 и 2048.\r\nСодержимое карты и настройки PMIC не меняются.","SDHC/SDXC test: CID, CSD, capacity, read LBA 0, 16 and 2048.\r\nCard contents and PMIC settings are unchanged.")}
 r:=sdLast.report
 if sdLast.err!=nil{return tr("Ошибка диагностики. Подробности в журнале ниже.","Diagnostic error. See the journal below.")}
 if r.Status!=0{return fmt.Sprintf(tr("Проверка прервана: CMD%d. Прочитано секторов: %d / 3.","Test stopped: CMD%d. Sectors read: %d / 3."),r.Command,len(r.Sectors))}
 return fmt.Sprintf(tr("Прочитано секторов: %d / 3. Ёмкость: %.2f ГБ.\r\nЭто выборочная проверка, а не тест всей поверхности.","Sectors read: %d / 3. Capacity: %.2f GB.\r\nThis is a sample check, not a full media test."),len(r.Sectors),float64(r.Capacity)/1e9)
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
 case 10:return tr("Ошибка статуса R1 при CMD17","R1 status error on CMD17")
 case 11:return tr("Тайм-аут FIFO при чтении","FIFO read timeout")
 case 12:return tr("Тайм-аут завершения передачи","Data completion timeout")
 case 13:return tr("Ошибка IRQ при передаче данных","Data IRQ error")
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
  if r.CID!=[16]byte{}{fmt.Fprintf(&b,"CID: %X\r\n",r.CID)}
  if r.Capacity>0{fmt.Fprintf(&b,tr("Ёмкость по CSD: %d байт\r\n","CSD capacity: %d bytes\r\n"),r.Capacity)}
  for _,s:=range r.Sectors{
   fmt.Fprintf(&b,tr("LBA %d: 512 байт, CRC32 %08X","LBA %d: 512 bytes, CRC32 %08X"),s.LBA,s.CRC32)
   if s.LBA==0&&s.MBR{b.WriteString(" | 55AA")}
   if s.LBA==16&&s.BootMagic{b.WriteString(" | eGON.BT0")}
   b.WriteString("\r\n")
  }
  if r.Status!=0&&r.Command==17{fmt.Fprintf(&b,tr("LBA %d: получено %d/512 байт, не подтверждено\r\n","LBA %d: received %d/512 bytes, not verified\r\n"),r.LastLBA,r.Received)}
 }
 if e.err==nil&&r.Status!=0{b.WriteString(tr("Ошибка не доказывает физическую неисправность SD.\r\n","This error does not prove a physical SD failure.\r\n"))}
 b.WriteString(tr("Команды записи на SD не отправлялись.","No SD write commands were sent."))
 return b.String()
}
