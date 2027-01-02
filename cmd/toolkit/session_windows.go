package main

// Connection state is separate from the page and the operation that currently
// owns the transport. This file is used only on the UI goroutine, except for
// immutable scanGate copies sent to a scanner.
import (
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "time"
 "unsafe"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

type connectionState string
const (
 stateChecking connectionState=""
 stateReady connectionState="ready"
 stateMSC connectionState="usbtest"
 stateMSCParent connectionState="msc_parent"
 stateMSCParentTimeout connectionState="msc_parent_timeout"
 stateMSCDriverTimeout connectionState="msc_driver_timeout"
 stateMSCEjected connectionState="usbtest_ejected"
 stateMSCLost connectionState="usbtest_lost"
 stateMSCWait connectionState="usbtest_wait"
 stateBulkReady connectionState="bulk_ready"
 stateBulkDriver connectionState="bulk_driver"
 stateBulkWait connectionState="bulk_wait"
 stateHandoffTimeout connectionState="handoff_timeout"
 stateMismatch connectionState="session_mismatch"
 stateBlocked connectionState="blocked"
)
type gadgetMode uint8
const (
 gadgetNone gadgetMode=iota
 gadgetMSC
 gadgetBulk
)
const enumerationTimeout=30*time.Second

type handoff struct {
 mode gadgetMode
 serial,originKey,port string
 seen bool
 deadline time.Time
}
func (h handoff) active()bool{return h.mode!=gadgetNone}
func (h handoff) matches(mode gadgetMode,serial,port string)bool{
 return h.mode==mode&&h.serial!=""&&strings.EqualFold(h.serial,serial)&&
  (h.mode==gadgetMSC&&h.seen||h.port==""||port==""||winusb.SamePort(h.port,port))
}
func (h handoff) matchesFEL(key,port string)bool{
 if !h.seen{return false}
 if h.port!=""{return winusb.SamePort(h.port,port)}
 return h.originKey!=""&&key==h.originKey
}
func (h handoff) waiting(now time.Time)connectionState{
 if h.seen&&h.mode==gadgetMSC{return stateMSCLost}
 if !h.deadline.IsZero()&&!now.Before(h.deadline){return stateHandoffTimeout}
 if h.mode==gadgetMSC{return stateMSCWait}
 return stateBulkWait
}
func modeFor(r result)(gadgetMode,string){
 switch r.state{
 case stateMSC,stateMSCParent,stateMSCParentTimeout,stateMSCDriverTimeout,stateMSCWait,stateMSCEjected:
  return gadgetMSC,winusb.USBTestSerial(r.key)
 case stateBulkReady,stateBulkDriver:
  return gadgetBulk,winusb.BulkSerial(r.key)
 }
 return gadgetNone,""
}

// Normalize the final composite-interface component only; never compare
// a mere hub number or guessed port.
func adbPhysicalPort(p string)string{
 p=strings.ToUpper(p)
 if i:=strings.LastIndex(p,"#USBMI(");i>=0&&strings.HasSuffix(p,")"){p=p[:i]}
 return p
}
type adbRecoveryPermit struct{port string;until time.Time}
func(p adbRecoveryPermit)matches(port string,now time.Time)bool{
 return now.Before(p.until)&&winusb.SamePort(p.port,adbPhysicalPort(port))
}
type scanGate struct{
 flow handoff
 blocked,approved bool
 approvedKey string
 adbRecovery adbRecoveryPermit
}
// The matching serial identifies the board/mode (or fallback session).
// Terminal operations separately validate the live cookie. Location matching
// additionally ties the observed FEL to the USB attachment when available.
// A missing/conflicting location is not proof of the same returned board.
func (g scanGate) gadget(r result)result{
 mode,serial:=modeFor(r)
 if g.flow.active()&&mode!=gadgetNone&&!g.flow.matches(mode,serial,r.port){
  return result{state:stateMismatch,key:r.key,port:r.port,detail:"Unexpected USB session serial or location"}
 }
 if g.flow.active()&&!g.flow.deadline.IsZero()&&!time.Now().Before(g.flow.deadline){
  if r.state==stateMSCParent{r.state=stateMSCParentTimeout}
  if r.state==stateMSCWait{r.state=stateMSCDriverTimeout}
 }
 return r
}
func (g scanGate) felState(key,port string,now time.Time)connectionState{
 if g.blocked&&(!g.approved||key!=g.approvedKey)&&!g.adbRecovery.matches(port,now){return stateBlocked}
 if g.flow.active()&&!g.flow.matchesFEL(key,port){
  if g.flow.seen||(!g.flow.deadline.IsZero()&&!now.Before(g.flow.deadline)){
   return stateHandoffTimeout
  }
  return g.flow.waiting(now)
 }
 return stateReady
}

var (
 usbFlow handoff
 recoveryBlocked,recoveryApproved bool
 recoveryKey,recoveryReason string
 recoveryPath string
 adbRecovery adbRecoveryPermit
)
// Persist a small safety interlock, not a diagnostic log or counter. Before
// a mutating FEL worker begins, an incomplete operation must survive process
// termination. Only verified completion, confirmed ADB return + VERSION,
// or explicit recovery confirmation + VERSION may remove the marker.
func initRecovery(){
 dir,e:=os.UserConfigDir()
 if e!=nil{recoveryBlocked=true;recoveryReason=e.Error();return}
 recoveryPath=filepath.Join(dir,"Cinemood-FEL-Toolkit","recovery.pending")
 if b,e:=os.ReadFile(recoveryPath);e==nil{recoveryBlocked=true;recoveryReason=string(b)}else if !os.IsNotExist(e){recoveryBlocked=true;recoveryReason=e.Error()}
}
func writeRecovery(reason string)error{
 if recoveryPath==""{return fmt.Errorf("recovery marker directory unavailable")}
 if e:=os.MkdirAll(filepath.Dir(recoveryPath),0700);e!=nil{return e}
 // An existing marker is already fail-closed. Exclusive create avoids
 // replacing a marker belonging to another running copy of the utility.
 f,e:=os.OpenFile(recoveryPath,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
 if e!=nil{return e}
 _,e=f.WriteString(reason)
 if e==nil{e=f.Sync()}
 if x:=f.Close();e==nil{e=x}
 return e
}
var recoveryOwned bool
func beginProtected(kind string)error{
 if recoveryBlocked||recoveryOwned{return fmt.Errorf("previous operation must be recovered first")}
 if e:=writeRecovery(kind+" — operation not yet confirmed");e!=nil{
  recoveryBlocked=true;recoveryReason=e.Error();return fmt.Errorf("cannot acquire recovery interlock: %w",e)
 }
 recoveryOwned=true
 return nil
}
func latchRecovery(reason string){
 recoveryBlocked=true;recoveryApproved=false;recoveryKey="";recoveryReason=reason;adbRecovery=adbRecoveryPermit{}
 if !recoveryOwned{
  // Preserve a marker if one already exists. In-memory guard remains set
  // if storage is unavailable; warn with the original error as well.
  if e:=writeRecovery(reason);e!=nil&&!os.IsExist(e){recoveryReason+="; recovery marker: "+e.Error()}
 }
 recoveryOwned=false
}
func clearRecovery()bool{
 if recoveryPath==""{latchRecovery("recovery marker path unavailable");return false}
 if e:=os.Remove(recoveryPath);e!=nil&&!os.IsNotExist(e){latchRecovery(e.Error());return false}
 recoveryBlocked=false;recoveryApproved=false;recoveryOwned=false;recoveryKey="";recoveryReason="";adbRecovery=adbRecoveryPermit{}
 return true
}
func finishProtected(uncertain bool,reason string){
 if uncertain{latchRecovery(reason);return}
 if recoveryOwned{clearRecovery()}
}
func beginHandoff(mode gadgetMode,key,port,serial string){
 usbFlow=handoff{mode:mode,originKey:key,port:port,serial:serial,deadline:time.Now().Add(enumerationTimeout)}
}
func recoveryPermits(r result)bool{return recoveryApproved&&r.key==recoveryKey||adbRecovery.matches(r.port,time.Now())}
func observeHandoff(r result){
 mode,serial:=modeFor(r)
 if mode!=gadgetNone&&serial!=""{
  if !usbFlow.active(){usbFlow=handoff{mode:mode,serial:serial,port:r.port,seen:true,deadline:time.Now().Add(enumerationTimeout)};return}
  if usbFlow.matches(mode,serial,r.port){
   usbFlow.seen=true
   if r.port!=""&&(usbFlow.port==""||mode==gadgetMSC&&r.state!=stateMSCEjected){usbFlow.port=r.port}
   if recoveryOwned{clearRecovery()}
  }
 }
 if r.state==stateReady{
  if recoveryBlocked&&recoveryPermits(r)&&!clearRecovery(){return}
  if usbFlow.active()&&usbFlow.matchesFEL(r.key,r.port){
   if recoveryOwned{clearRecovery()}
   usbFlow=handoff{}
  }
 }
}
func confirmRecovery(){
 // This is a user attestation of a physical cold restart, not an automatic
 // reset nor a claim that VERSION proves physical power loss.
 if operationActive()||dirty||last.key==""||!strings.HasPrefix(last.key,"USB\\VID_1F3A&PID_EFE8"){return}
 if last.state!=stateBlocked&&last.state!=stateHandoffTimeout{return}
 g,key:=generation,last.key
 prompt:=tr("Подтверждайте только после завершения всех операций: отключите USB, полностью выключите кубик, затем снова войдите в FEL. Вы действительно выполнили холодный перезапуск? Программа только проверит VERSION; повреждённые данные не восстанавливаются автоматически.","Confirm only after all disk activity has finished: unplug USB, fully power off the projector, then enter FEL again. Have you actually completed a cold restart? The program will only verify VERSION; damaged data is not automatically recovered.")
 if adbRecovery.until.After(time.Now()){
  prompt=tr("Это тот же кубик, который был перезагружен из Android? После подтверждения Toolkit проверит FEL. Повреждённые данные не восстанавливаются автоматически.","Is this the same projector rebooted from Android? Toolkit will verify FEL after confirmation. Damaged data is not automatically recovered.")
 }
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6||generation!=g||dirty||operationActive()||last.key!=key{return}
 if !recoveryBlocked{latchRecovery("Previous USB handoff not confirmed")}
 usbFlow=handoff{}
 recoveryApproved=true;recoveryKey=key
 generation++;dirty=true;startScan(true);render()
}

type operationKind uint8
const (
 opIdle operationKind=iota
 opPower
 opSD
 opMSC
 opBulk
 opEject
 opADB
)
func activeOperation()operationKind{
 switch{
 case powerKind!="":return opPower
 case sdActive:return opSD
 case usbTestActive:return opMSC
 case bulkActive:return opBulk
 case mscEjectActive:return opEject
 case rebootPending:return opADB
 }
 return opIdle
}
func operationActive()bool{return activeOperation()!=opIdle}
func felAvailable()bool{return last.state==stateReady&&!dirty&&!recoveryBlocked&&!usbFlow.active()&&!mscEjectWaiting}
func canUseFEL()bool{return felAvailable()&&!operationActive()}
var rebootStarted bool
var rebootQueued adbTarget
var rebootGeneration uint64
func maybeStartADB(){
 if !rebootPending||rebootStarted||busy{return}
 if dirty||generation!=rebootGeneration{rebootPending=false;render();return}
 found:=false
 for _,target:=range last.targets{if target.key==rebootQueued.key&&target.serial==rebootQueued.serial{found=true;break}}
 if !found{rebootPending=false;render();return}
 rebootStarted=true;target:=rebootQueued
 go func(){sent,e:=rebootTarget(target);rebootResults<-rebootResult{sent,e}}()
}
func cancelQueuedOperations(){
 if rebootPending&&!rebootStarted{rebootPending=false}
 if mscEjectActive&&!mscEjectStarted{mscEjectActive=false;mscEjectNotice=tr("USB изменился до отправки команды.","USB changed before dispatch.")}
 if powerKind!=""&&!powerStarted{powerKind="";powerStopping=false;powerError="Connection changed before operation"}
 if sdActive&&!sdStarted{sdActive=false}
 if usbTestActive&&!usbTestStarted{usbTestActive=false;usbTestLine("Cancelled before dispatch: USB changed")}
 if bulkActive&&!bulkStarted{bulkActive=false;bulkLine("Cancelled before dispatch: USB changed")}
}
