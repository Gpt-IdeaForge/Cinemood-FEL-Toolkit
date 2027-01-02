package main

import (
 "context"
 "fmt"
 "strings"
 "time"
 "unsafe"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

const monitorInterval=30*time.Second

type powerEvent struct{
 sample *power.Sample
 done,sent,blocked bool
 observed string // "absent", "fel", "unknown"
 err error
}

// All these are UI-thread state. Only the worker accesses the exclusive USB
// transport. It reports immutable results to the UI thread via powerEvents.
var(
 powerKind,powerKey string
 powerGeneration uint64
 powerStarted,powerStopping,closingAfterPower bool
 powerCancel context.CancelFunc
 powerEvents=make(chan powerEvent,8)
 latestSample *power.Sample
 powerHistory []power.Sample
 lastPowerLog string
 powerError string
)

func felKey(d winusb.Device)string{return winusb.FELKey(d)}

func powerBody()string{
 if powerKind=="poweroff"{return tr("Отправляем команду выключения PMIC…\r\nНе отключайте USB до завершения операции.","Sending the PMIC power-off command…\r\nDo not unplug USB until the operation completes.")}
 if powerKind=="restart"{return tr("Перезапускаем A33 через watchdog…\r\nОжидаем изменения USB-подключения.","Restarting A33 via watchdog…\r\nWaiting for USB connection changes.")}
 if latestSample==nil{
  if powerError!=""{return tr("Ошибка: ","Error: ")+powerError}
  if powerKind=="monitor"{
   if powerStopping{return tr("Останавливаем мониторинг…","Stopping monitoring…")}
   return tr("Инициализация PMIC и чтение параметров аккумулятора…","Initializing PMIC and reading battery parameters…")
  }
  return tr("Мониторинг показывает напряжение, токи заряда и разряда,\r\nсостояние зарядки и процент заряда по PMIC.\r\nПервый замер сразу, затем каждые 30 секунд. Настройки зарядки не меняются.","Monitoring displays voltage, charge/discharge currents,\r\ncharging status and the PMIC fuel-gauge percentage.\r\nFirst sample immediately, then every 30 seconds. Charging settings are not changed.")
 }
 s:=latestSample
 voltage:=fmt.Sprintf("%.3f",s.Voltage)
 if !english{voltage=strings.ReplaceAll(voltage,".",",")}
 yesNo:=func(v bool)string{if v{return tr("Да","Yes")};return tr("Нет","No")}
 soc:="—"
 if s.GaugeValid{soc=fmt.Sprintf("%d%%",s.SOC)}
 first:=fmt.Sprintf(tr("Напряжение: %s В     Заряд аккумулятора: %s","Voltage: %s V     State of charge: %s"),voltage,soc)
 second:=fmt.Sprintf(tr("Ток заряда: %d мА     Ток разряда: %d мА     Заряжается: %s","Charge: %d mA     Discharge: %d mA     Charging: %s"),s.Charge,s.Discharge,yesNo(s.Charging))
 third:=tr("Достоверность SOC по PMIC: ","PMIC gauge valid: ")+yesNo(s.GaugeValid)
 if !s.CapacityConfigured{third+=tr(" · Ёмкость не настроена"," · Capacity not configured")}
 state:=tr("Мониторинг остановлен","Monitoring stopped")
 if powerKind=="monitor"{state=tr("Обновление каждые 30 секунд","Updates every 30 seconds")}
 if powerStopping{state=tr("Останавливаем мониторинг…","Stopping monitoring…")}
 if powerError!=""{state=tr("Ошибка: ","Error: ")+powerError}
 fourth:=s.At.Format("15:04:05")+"  |  "+state
 return first+"\r\n"+second+"\r\n"+third+"\r\n"+fourth
}

func clearPowerHistory(){
 latestSample=nil;powerHistory=nil;powerError="";lastPowerLog="";if controls["powerlog"]!=0{text("powerlog","")}
}
func formatPowerLog()string{
 var b strings.Builder
 for i,s:=range powerHistory{
  if i>0{b.WriteString("\r\n")}
  volt:=fmt.Sprintf("%.3f",s.Voltage);if !english{volt=strings.ReplaceAll(volt,".",",")}
  soc:="—";if s.GaugeValid{soc=fmt.Sprintf("%d%%",s.SOC)}
  chargeState:=tr("нет","no");if s.Charging{chargeState=tr("да","yes")}
  valid:=tr("нет","no");if s.GaugeValid{valid=tr("да","yes")}
  fmt.Fprintf(&b,tr("%s | %s В | +%d мА | −%d мА | Зарядка: %s | SOC: %s | Достоверен: %s","%s | %s V | +%d mA | −%d mA | Charging: %s | SOC: %s | Valid: %s"),s.At.Format("15:04:05"),volt,s.Charge,s.Discharge,chargeState,soc,valid)
 }
 return b.String()
}
func queuePower(kind string){
 if (kind=="monitor"&&page!=3)||(kind!="monitor"&&page!=2)||!canUseFEL(){return}
 powerKind=kind;powerKey=last.key;powerGeneration=generation
 powerStarted=false;powerStopping=false;powerError=""
 if kind=="monitor"{clearPowerHistory()}
 render()
 maybeStartPower()
}
func maybeStartPower(){
 if powerKind==""||powerStarted||busy{return}
 if !felAvailable()||(powerKind=="monitor"&&page!=3)||(powerKind!="monitor"&&page!=2)||generation!=powerGeneration||last.state!="ready"||last.key!=powerKey{
  powerKind="";powerStopping=false;render();return
 }
 if e:=beginProtected("Power "+powerKind);e!=nil{powerKind="";powerError=e.Error();render();return}
 ctx,cancel:=context.WithCancel(context.Background())
 powerCancel=cancel;powerStarted=true
 key,kind:=powerKey,powerKind
 go func(){
  ev:=runPower(ctx,key,kind)
  ev.done=true
  if ev.sent{
   // Let the USB stack re-enumerate; this only observes presence, never
   // repeats shutdown or reset. Presence does not prove a full power cycle.
   time.Sleep(2*time.Second)
   inv,e:=winusb.Scan()
   if e!=nil{ev.observed="unknown"}else if len(inv.FEL)==0{ev.observed="absent"}else{ev.observed="fel"}
  }
  powerEvents<-ev
 }()
}
func stopMonitor(){
 if powerKind!="monitor"||powerStopping{return}
 if !powerStarted{powerKind="";render();return}
 powerStopping=true
 if powerCancel!=nil{powerCancel()}
 render()
}

func runPower(ctx context.Context,key,kind string)(out powerEvent){
 if ctx.Err()!=nil{return}
 t,v,retry,e:=openFELSession(key)
 if e!=nil{out.err=e;out.blocked=!retry;return}
 defer t.Close()
 if ctx.Err()!=nil{return}
 m,e:=fel.NewMMIO(t,v)
 if e!=nil{out.err=e;out.blocked=true;return}
 defer func(){
  if e:=m.Close();e!=nil{
   out.blocked=true
   if out.err==nil{out.err=e}else{out.err=fmt.Errorf("%v; %w",out.err,e)}
  }
 }()
 if kind=="restart"{out.sent,out.err=power.RebootA33(m);return}
 p,e:=power.Open(m);if e!=nil{out.err=e;return}
 if kind=="poweroff"{out.sent,out.err=p.PowerOff();return}
 if kind!="monitor"{out.err=fmt.Errorf("unknown power operation");return}
 out.err=monitorSamples(ctx,monitorInterval,p.ReadBattery,func(s power.Sample)bool{
  select{case powerEvents<-powerEvent{sample:&s}:return true;case <-ctx.Done():return false}
 })
 return
}

// Read first, then wait. No initial ticker delay; cancellation stops the wait.
func monitorSamples(ctx context.Context,interval time.Duration,read func()(power.Sample,error),publish func(power.Sample)bool)error{
 for ctx.Err()==nil{
  s,e:=read();if e!=nil{return e}
  if ctx.Err()!=nil||!publish(s){return nil}
  timer:=time.NewTimer(interval)
  select{case <-timer.C:case <-ctx.Done():timer.Stop();return nil}
 }
 return nil
}

func handlePowerEvents(){
 for {
  select{
  case ev:=<-powerEvents:
   if ev.sample!=nil{
    latestSample=ev.sample
    powerHistory=append(powerHistory,*ev.sample)
    if len(powerHistory)>2000{powerHistory=powerHistory[len(powerHistory)-2000:]}
    render();continue
   }
   if !ev.done{continue}
   kind:=powerKind
   powerKind="";powerStarted=false;powerStopping=false
   if powerCancel!=nil{powerCancel();powerCancel=nil}
   if ev.err!=nil{powerError=ev.err.Error()}
   finishProtected(ev.blocked||ev.sent&&ev.err!=nil,powerError)
   if closingAfterPower{destroyWindow.Call(mainWindow);return}
   dirty=true
   if ev.sent{
    // Do not continue to show a stale FEL connection during a reset.
    page=1;last=result{};dirty=true
    message:=tr("Команда выключения отправлена.","Power-off command sent.")
    if kind=="restart"{message=tr("Команда перезагрузки отправлена.","Reboot command sent.")}
    if ev.err!=nil{message+=tr("\r\nПодтверждение потеряно, возможно из-за отключения USB.","\r\nAcknowledgement lost, possibly due to USB disconnect.")}
    switch ev.observed{
    case "absent":message+=tr("\r\nFEL больше не обнаружен.","\r\nFEL is no longer detected.")
    case "fel":message+=tr("\r\nFEL всё ещё доступен или устройство вернулось в FEL.","\r\nFEL remains available or the device returned to FEL.")
    default:message+=tr("\r\nНе удалось проверить состояние USB.","\r\nCould not check USB state.")
    }
    message+=tr("\r\nКоманда не будет повторена автоматически.","\r\nThe command will not be automatically repeated.")
    msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(message))),uintptr(unsafe.Pointer(w(windowTitle))),0x40)
   }else if ev.blocked{
    // Do not issue even a VERSION request after a partial protocol transfer
    // until the user reconnects the device.
    page=1
    last=result{state:stateBlocked,key:powerKey,detail:powerError}
   }else if ev.err!=nil&&kind!="monitor"{
    msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(ev.err.Error()))),uintptr(unsafe.Pointer(w(tr("Команда не отправлена","Command not sent")))),0x30)
   }
   render()
   if !busy{startScan(false)}
  default:return
  }
 }
}
