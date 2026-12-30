package main

import (
 "time"
 "unsafe"
 "strings"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

const mscEjectTimeout=30*time.Second
var (
 mscEjectActive,mscEjectWaiting bool
 mscEjectNotice,mscEjectKey string
 mscEjectDeadline time.Time
 mscEjectResults=make(chan error,1)
)
func mscEjectBody()string{
 if mscEjectActive{return tr("Windows проверяет, свободен ли диск, и завершает операции записи. Не отключайте кабель.","Windows is checking that the disk is idle and completing writes. Do not disconnect the cable.")}
 if mscEjectWaiting{return tr("Windows приняла безопасное извлечение. Ожидается завершение записи в SD и подтверждённый возврат в FEL (до 30 секунд).", "Windows accepted safe removal. Waiting for pending SD writes and confirmed FEL return (up to 30 seconds).")}
 return mscEjectNotice
}
func mscEjectAllowed(r result,launchSerial string)bool{
 if (r.state!=stateMSC&&r.state!=stateMSCParent&&r.state!=stateMSCParentTimeout)||winusb.USBTestSerial(r.key)==""||!strings.EqualFold(r.driver,"USBSTOR")||r.problem!=0{return false}
 return launchSerial==""||strings.EqualFold(winusb.USBTestSerial(r.key),launchSerial)
}
func queueMSCEject(){
 if (page!=1&&page!=5)||dirty||busy||operationActive()||mscEjectWaiting||!mscEjectAllowed(last,usbTestSerial){return}
 g,key:=generation,last.key
 prompt:=tr("Завершить Mass Storage и вернуться в FEL? Закройте USB Image Tool, окна диска и другие программы, остановите копирование. Windows должна разрешить безопасное извлечение. RAM-диск будет потерян. Если диск занят, операция не выполняется.","Finish Mass Storage and return to FEL? Close USB Image Tool, disk windows and other programs; stop copying. Windows must permit safe removal. RAM disk data will be lost. If the disk is busy, the operation will not proceed.")
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||g!=generation||dirty||busy||operationActive()||last.key!=key||!mscEjectAllowed(last,usbTestSerial){return}
 mscEjectActive=true;mscEjectNotice="";mscEjectKey=key
 // Invalidate any result already being collected by the background scanner.
 generation++;advancePending=false
 if page==5{usbTestLine(tr("Запрос безопасного извлечения Windows…","Requesting Windows safe removal…"))}
 render()
 go func(){mscEjectResults<-winusb.RequestMSCEject(key)}()
}
func handleMSCEject(){
 select{
 case e:=<-mscEjectResults:
  mscEjectActive=false
  if e!=nil{
   mscEjectNotice=tr("Windows не разрешила извлечение. Закройте программы, работающие с диском, и повторите. Сброс не отправлен.","Windows refused safe removal. Close programs using the disk and retry. No reset was sent.")+"\r\n"+e.Error()
   if page==5{usbTestLine(mscEjectNotice)}
  }else{
   mscEjectWaiting=true;mscEjectDeadline=time.Now().Add(mscEjectTimeout)
   if page==5{usbTestLine(tr("Windows: безопасное извлечение подтверждено; ожидаем FEL.","Windows: safe removal accepted; waiting for FEL."))}
  }
  dirty=true;usbTestWait=time.Time{}
  if !busy{startScan(false)}
  render()
 default:
 }
 if mscEjectWaiting&&!time.Now().Before(mscEjectDeadline){
  mscEjectWaiting=false
  mscEjectNotice=tr("Запрос извлечения принят Windows, но возврат в FEL не подтверждён. Если диск безопасно извлечён, удерживайте «Вправо». Принудительный сброс не отправлялся.","Windows accepted removal, but FEL return was not confirmed. If the disk is safely ejected, hold Right. No forced reset was sent.")
  if page==5{usbTestLine(mscEjectNotice)}
  render()
 }
}
func observeMSCEject(r result){
 if r.state=="ready"{
  if mscEjectWaiting&&page==5{usbTestLine(tr("FEL подтверждён.","FEL verified."))}
  mscEjectWaiting=false;mscEjectNotice="";mscEjectKey=""
 }else if (r.state==stateMSC||r.state==stateMSCParent)&&mscEjectKey!=""&&!strings.EqualFold(r.key,mscEjectKey){
  mscEjectWaiting=false;mscEjectNotice=tr("Обнаружен другой USB-диск; возврат прежнего устройства не подтверждён.","A different USB disk appeared; return of the previous device is unconfirmed.")
 }
}
