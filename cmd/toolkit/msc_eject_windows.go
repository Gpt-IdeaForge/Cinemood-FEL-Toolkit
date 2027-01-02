package main

import (
 "errors"
 "encoding/hex"
 "fmt"
 "os"
 "runtime"
 "strings"
 "syscall"
 "time"
 "unsafe"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)
const mscEjectTimeout=30*time.Second
type mscExitResult struct{sent bool;err error}
var (
 mscEjectActive,mscEjectStarted,mscEjectWaiting bool
 mscEjectNotice,mscEjectKey,mscEjectPort string
 mscEjectGeneration uint64
 mscEjectDeadline time.Time
 mscEjectResults=make(chan mscExitResult,1)
)
func mscEjectBody()string{
 if mscEjectActive{return tr("Проверяем диск, блокируем тома и завершаем запись. Может потребоваться разрешение администратора. Не отключайте кабель.","Checking disk, locking volumes and flushing writes. Administrator approval may be needed. Do not disconnect the cable.")}
 if mscEjectWaiting{return tr("Команда завершения USB Mass Storage отправлена. Ожидается подтверждённый возврат в FEL (до 30 секунд).", "USB Mass Storage exit command sent. Waiting for verified FEL (up to 30 seconds).")}
 return mscEjectNotice
}
func mscEjectAllowed(r result,launchSerial string)bool{
 if r.state!=stateMSC||winusb.USBTestSerial(r.key)==""||r.port==""||!winusb.SupportsMSCExit(r.hardware)||!strings.EqualFold(r.driver,"USBSTOR")||r.problem!=0{return false}
 return launchSerial==""||strings.EqualFold(winusb.USBTestSerial(r.key),launchSerial)
}
func mscEjectPrompt(known,sd bool)string{
 if known&&sd{return tr("Извлечь SD-карту и вернуться в FEL?","Eject the SD card and return to FEL?")}
 if known{return tr("Извлечь диск и вернуться в FEL? Содержимое RAM-диска будет потеряно.","Eject the disk and return to FEL? RAM disk contents will be lost.")}
 return tr("Извлечь диск и вернуться в FEL? Если это RAM-диск, его содержимое будет потеряно.","Eject the disk and return to FEL? If this is a RAM disk, its contents will be lost.")
}
func queueMSCEject(){
 if (page!=1&&page!=5)||dirty||operationActive()||mscEjectWaiting||!mscEjectAllowed(last,usbTestSerial){return}
 g,key,port:=generation,last.key,last.port
 prompt:=mscEjectPrompt(usbTestSession,usbSessionSD)
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||g!=generation||dirty||operationActive()||last.key!=key||last.port!=port||!mscEjectAllowed(last,usbTestSerial){return}
 mscEjectActive=true;mscEjectStarted=false;mscEjectNotice="";mscEjectKey=key;mscEjectPort=port;mscEjectGeneration=g
 advancePending=false
 usbTestLine(tr("Запрос завершения Mass Storage…","Requesting explicit Mass Storage exit…"))
 render();maybeStartMSCEject()
}
func maybeStartMSCEject(){
 if !mscEjectActive||mscEjectStarted||busy{return}
 if dirty||generation!=mscEjectGeneration||last.key!=mscEjectKey||last.port!=mscEjectPort||!mscEjectAllowed(last,usbTestSerial){
  mscEjectActive=false;mscEjectNotice=tr("Устройство изменилось до отправки команды.","Device changed before command dispatch.");render();return
 }
 mscEjectStarted=true
 key,port,en,cookie:=mscEjectKey,mscEjectPort,english,usbTestCookie
 go func(){
  sent,e:=winusb.RequestMSCExit(key,port,cookie)
  // Elevate only before a terminal command was attempted, never resend
  // an uncertain command. The helper validates the same identity again.
  if !sent&&(errors.Is(e,syscall.Errno(5))||errors.Is(e,syscall.Errno(1314))){sent,e=elevatedMSCExit(key,port,en,cookie)}
  mscEjectResults<-mscExitResult{sent,e}
 }()
}
func handleMSCEject(){
 select{
 case ev:=<-mscEjectResults:
  mscEjectActive=false;mscEjectStarted=false
  if !ev.sent{
   mscEjectNotice=tr("Не удалось безопасно завершить Mass Storage. Закройте программы, работающие с диском, и повторите. Команда возврата не отправлялась.","Could not safely finish Mass Storage. Close programs using the disk and retry. The return command was not dispatched.")
   if ev.err!=nil{mscEjectNotice+="\r\n"+ev.err.Error()}
   usbTestLine(mscEjectNotice)
  }else{
   mscEjectWaiting=true;mscEjectDeadline=time.Now().Add(mscEjectTimeout)
   note:=tr("Команда завершения USB Mass Storage отправлена; ждём FEL.","USB Mass Storage exit command attempted; waiting for FEL.")
   if ev.err!=nil{note+="\r\n"+ev.err.Error()}
   usbTestLine(note)
  }
  generation++;dirty=true;usbTestWait=time.Time{}
  if !busy{startScan(false)}
  render()
 default:
 }
 if mscEjectWaiting&&!time.Now().Before(mscEjectDeadline){
  mscEjectWaiting=false
  mscEjectNotice=tr("Возврат в FEL не подтверждён. Не повторяйте запись или сброс вслепую. Если работа с диском завершена, удерживайте кнопку «Вправо» на кубике в течение 3 секунд.","FEL return not confirmed. Do not blindly retry writing or resetting. If disk activity is finished, hold the Right button on the projector for 3 seconds.")
  usbTestLine(mscEjectNotice);render()
 }
}
func observeMSCEject(r result){
 if r.state==stateReady{
  if mscEjectWaiting{usbTestLine(tr("FEL подтверждён.","FEL verified."))}
  mscEjectWaiting=false;mscEjectNotice="";mscEjectKey=""
 }else if r.state==stateMismatch&&mscEjectWaiting{
  mscEjectWaiting=false;mscEjectNotice=tr("Обнаружен другой USB-сеанс; возврат прежнего устройства не подтверждён.","A different USB session appeared; return of the previous device is unconfirmed.")
 }
}
// Native runas only on access denial. The child accepts only an MSC identity
// and calls the same exact-target checks; it never creates another UI instance.
type shellExecuteInfo struct{
 Size,Mask uint32
 Window,Verb,File,Parameters,Directory uintptr
 Show int32
 Instance,IDList,Class,ClassKey uintptr
 Hotkey uint32
 Monitor,Process uintptr
}
func elevatedMSCExit(key,port string,en bool,cookie [8]byte)(bool,error){
 exe,e:=os.Executable();if e!=nil{return false,e}
 lang:="ru";if en{lang="en"}
 args:="--msc-exit "+syscall.EscapeArg(key)+" "+syscall.EscapeArg(port)+" "+lang+" "+hex.EncodeToString(cookie[:])
 verb,f,a:=w("runas"),w(exe),w(args)
 p:=shellExecuteInfo{Mask:0x140,Show:0,Verb:uintptr(unsafe.Pointer(verb)),File:uintptr(unsafe.Pointer(f)),Parameters:uintptr(unsafe.Pointer(a))}
 p.Size=uint32(unsafe.Sizeof(p))
 r,_,e:=shell.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&p)))
 runtime.KeepAlive(verb);runtime.KeepAlive(f);runtime.KeepAlive(a)
 if r==0||p.Process==0{return false,fmt.Errorf("administrator request not completed: %w",e)}
 defer syscall.CloseHandle(syscall.Handle(p.Process))
 status,_,e:=kernel.NewProc("WaitForSingleObject").Call(p.Process,0xffffffff)
 if status!=0{return true,fmt.Errorf("elevated exit result unknown: %w",e)}
 var code uint32
 r,_,e=kernel.NewProc("GetExitCodeProcess").Call(p.Process,uintptr(unsafe.Pointer(&code)))
 if r==0{return true,fmt.Errorf("elevated exit result unknown: %w",e)}
 switch code{
 case 0:return true,nil
 case 2:return true,fmt.Errorf("elevated terminal command acknowledgement uncertain")
 case 3:return false,fmt.Errorf("elevated safe exit refused; see helper message")
 default:return true,fmt.Errorf("elevated helper exited unexpectedly: %d",code)
 }
}
func mscExitHelper(args []string)int{
 if len(args)!=5||args[0]!="--msc-exit"||winusb.USBTestSerial(args[1])==""||args[2]==""||(args[3]!="ru"&&args[3]!="en"){return 3}
 english=args[3]=="en"
 var cookie [8]byte;b,e:=hex.DecodeString(args[4]);if e!=nil||len(b)!=8{return 3};copy(cookie[:],b)
 sent,e:=winusb.RequestMSCExit(args[1],args[2],cookie)
 if e!=nil{
  msgBox.Call(0,uintptr(unsafe.Pointer(w(e.Error()))),uintptr(unsafe.Pointer(w(windowTitle))),0x30)
 }
 if sent{if e==nil{return 0};return 2}
 return 3
}
