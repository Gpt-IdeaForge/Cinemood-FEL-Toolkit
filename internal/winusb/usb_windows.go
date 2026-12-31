// Windows USB enumeration and native WinUSB transport. No libusb or external binaries.
package winusb

import (
 "fmt"
 "io"
 "runtime"
 "strings"
 "syscall"
 "unsafe"
)

type guid struct { D1 uint32; D2,D3 uint16; D4 [8]byte }
type devInfo struct { Size uint32; Class guid; Inst uint32; Reserved uintptr }
var (
 setup=syscall.NewLazyDLL("setupapi.dll")
 cfg=syscall.NewLazyDLL("cfgmgr32.dll")
 usb=syscall.NewLazyDLL("winusb.dll")
 adv=syscall.NewLazyDLL("advapi32.dll")
 ole=syscall.NewLazyDLL("ole32.dll")
 getDevs=setup.NewProc("SetupDiGetClassDevsW")
 enumDev=setup.NewProc("SetupDiEnumDeviceInfo")
 getProp=setup.NewProc("SetupDiGetDeviceRegistryPropertyW")
 getID=setup.NewProc("SetupDiGetDeviceInstanceIdW")
 destroy=setup.NewProc("SetupDiDestroyDeviceInfoList")
 openKey=setup.NewProc("SetupDiOpenDevRegKey")
 queryReg=adv.NewProc("RegQueryValueExW")
 closeKey=adv.NewProc("RegCloseKey")
 parseGUID=ole.NewProc("CLSIDFromString")
 listSize=cfg.NewProc("CM_Get_Device_Interface_List_SizeW")
 listPaths=cfg.NewProc("CM_Get_Device_Interface_ListW")
 nodeStatus=cfg.NewProc("CM_Get_DevNode_Status")
 nodeParent=cfg.NewProc("CM_Get_Parent")
 initialize=usb.NewProc("WinUsb_Initialize")
 free=usb.NewProc("WinUsb_Free")
 queryInterface=usb.NewProc("WinUsb_QueryInterfaceSettings")
 queryPipe=usb.NewProc("WinUsb_QueryPipe")
 setPolicy=usb.NewProc("WinUsb_SetPipePolicy")
 readPipe=usb.NewProc("WinUsb_ReadPipe")
 writePipe=usb.NewProc("WinUsb_WritePipe")
 controlTransfer=usb.NewProc("WinUsb_ControlTransfer")
)
func w(s string)*uint16{p,_:=syscall.UTF16PtrFromString(s);return p}
func strings16(b []uint16)[]string{
 var out []string
 for len(b)>0&&b[0]!=0{
  i:=0;for i<len(b)&&b[i]!=0{i++}
  out=append(out,syscall.UTF16ToString(b[:i]))
  if i==len(b){break};b=b[i+1:]
 }
 return out
}
func prop(h uintptr,d *devInfo,kind uintptr)[]string{
 b:=make([]uint16,16384);var typ,need uint32
 r,_,_:=getProp.Call(h,uintptr(unsafe.Pointer(d)),kind,uintptr(unsafe.Pointer(&typ)),uintptr(unsafe.Pointer(&b[0])),uintptr(len(b)*2),uintptr(unsafe.Pointer(&need)))
 if r==0||need>uint32(len(b)*2){return nil}
 return strings16(b[:need/2])
}
func first(b []string)string{if len(b)>0{return b[0]};return ""}
func registryGUIDs(h uintptr,d *devInfo)[]string{
 var out []string
 for _,which:=range []uintptr{1,2}{
  key,_,_:=openKey.Call(h,uintptr(unsafe.Pointer(d)),1,0,which,1)
  if key==^uintptr(0){continue}
  for _,name:=range []string{"DeviceInterfaceGUIDs","DeviceInterfaceGUID"}{
   b:=make([]uint16,2048);size:=uint32(len(b)*2);var kind uint32
   r,_,_:=queryReg.Call(key,uintptr(unsafe.Pointer(w(name))),0,uintptr(unsafe.Pointer(&kind)),uintptr(unsafe.Pointer(&b[0])),uintptr(unsafe.Pointer(&size)))
   if r==0&&(kind==1||kind==7)&&size<=uint32(len(b)*2){out=append(out,strings16(b[:size/2])...)}
  }
  closeKey.Call(key)
 }
 return out
}
func deviceID(h uintptr,d *devInfo)(string,error){
 id:=make([]uint16,1024)
 r,_,e:=getID.Call(h,uintptr(unsafe.Pointer(d)),uintptr(unsafe.Pointer(&id[0])),uintptr(len(id)),0)
 if r==0{return "",fmt.Errorf("SetupDiGetDeviceInstanceId: %w",e)}
 return syscall.UTF16ToString(id),nil
}
func guidString(g guid)string{
 return fmt.Sprintf("{%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X}",g.D1,g.D2,g.D3,g.D4[0],g.D4[1],g.D4[2],g.D4[3],g.D4[4],g.D4[5],g.D4[6],g.D4[7])
}
// Registered interface instances catch vendor ADB drivers whose compatible
// IDs do not expose FF/42/01. They are present interfaces, not stale drivers.
func adbInterfaceIDs()map[string]bool{
 ids:=map[string]bool{}
 var g guid
 r,_,_:=parseGUID.Call(uintptr(unsafe.Pointer(w(ADBGUID))),uintptr(unsafe.Pointer(&g)))
 if r!=0{return ids}
 h,_,_:=getDevs.Call(uintptr(unsafe.Pointer(&g)),0,0,0x12)
 if h==^uintptr(0){return ids}
 defer destroy.Call(h)
 for i:=uintptr(0);;i++{
  d:=devInfo{};d.Size=uint32(unsafe.Sizeof(d))
  r,_,_:=enumDev.Call(h,i,uintptr(unsafe.Pointer(&d)))
  if r==0{break}
  if id,e:=deviceID(h,&d);e==nil{ids[strings.ToUpper(id)]=true}
 }
 return ids
}
// Scan includes present USB devnodes even without a driver and checks actual
// Config Manager problem codes instead of treating all unrelated USB devices as FEL.
func Scan()(Inventory,error){
 var result Inventory
 mscNodes:=map[uint32]int{}
 adbIDs:=adbInterfaceIDs()
 h,_,e:=getDevs.Call(0,uintptr(unsafe.Pointer(w("USB"))),0,0x06)
 if h==^uintptr(0){return result,fmt.Errorf("SetupDiGetClassDevs: %w",e)}
 defer destroy.Call(h)
 for i:=uintptr(0);;i++ {
  d:=devInfo{};d.Size=uint32(unsafe.Sizeof(d))
  r,_,e:=enumDev.Call(h,i,uintptr(unsafe.Pointer(&d)))
  if r==0{
   if e==syscall.Errno(259){break}
   return result,fmt.Errorf("SetupDiEnumDeviceInfo: %w",e)
  }
  instance,e:=deviceID(h,&d);if e!=nil{return result,fmt.Errorf("USB device identity: %w",e)}
  hardware:=prop(h,&d,1)
  compatible:=prop(h,&d,2)
  service:=first(prop(h,&d,4))
  name:=first(prop(h,&d,12));if name==""{name=first(prop(h,&d,0))}
  class:=first(prop(h,&d,7))
  var flags,problem uint32
  ret,_,_:=nodeStatus.Call(uintptr(unsafe.Pointer(&flags)),uintptr(unsafe.Pointer(&problem)),uintptr(d.Inst),0)
  known:=ret==0
  if !known||flags&0x400==0{problem=0} // DN_HAS_PROBLEM
  ev:=usbEvidence{instance:instance,hardware:hardware,compatible:compatible,name:name,class:class,classGUID:guidString(d.Class),adbInterface:adbIDs[strings.ToUpper(instance)],problem:problem}
  kind:=classify(ev)
  // A registered interface GUID in the device registry can supplement the
  // interface enumeration, including alternate vendor WinUSB INF files.
  var guids []string
  if kind=="fel"||kind=="adb"||kind=="bulk"||strings.EqualFold(service,"WinUSB"){
   guids=registryGUIDs(h,&d)
   if kind!="fel"&&kind!="bulk"&&!ev.adbInterface{
    for _,g:=range guids{if strings.EqualFold(g,ADBGUID){ev.adbInterface=true;kind=classify(ev);break}}
   }
  }
  if kind==""{continue}
  dev:=Device{Instance:instance,Service:service,Name:name,Location:first(prop(h,&d,0x23)),HardwareID:first(hardware),GUIDs:guids,Problem:problem,StatusKnown:known,Started:flags&0x8!=0}
  if dev.HardwareID==""{
   // Show the hardware part of the instance, not the serial or instance suffix.
   parts:=strings.Split(instance,"\\")
   if len(parts)>=2{dev.HardwareID=parts[0]+"\\"+parts[1]}
  }
  switch kind{case "fel":result.FEL=append(result.FEL,dev);case "adb":result.ADB=append(result.ADB,dev);case "unknown":result.Unknown=append(result.Unknown,dev);case "usbtest":mscNodes[d.Inst]=len(result.USBTest);result.USBTest=append(result.USBTest,dev);case "bulk":result.Bulk=append(result.Bulk,dev)}
 }
 if len(mscNodes)!=0{
  // Do not open a disk handle or send storage commands during background
  // polling. The enabled disk interface is real PnP evidence, not a capacity
  // or filesystem check, and won't keep a removable disk busy.
  for i,paths:=range presentMSCDiskNodes(mscNodes){result.USBTest[i].DiskPresent=len(paths)>0;result.USBTest[i].DiskPaths=paths}
 }
 return result,nil
}
// Enumerate enabled GUID_DEVINTERFACE_DISK instances and walk their devnode
// parents. Never identify a disk by a drive letter, label or display name.
func presentMSCDiskNodes(mscNodes map[uint32]int)map[int][]string{
 out:=map[int][]string{}
 var g guid
 if r,_,_:=parseGUID.Call(uintptr(unsafe.Pointer(w("{53F56307-B6BF-11D0-94F2-00A0C91EFB8B}"))),uintptr(unsafe.Pointer(&g)));r!=0{return out}
 h,_,_:=getDevs.Call(uintptr(unsafe.Pointer(&g)),0,0,0x12) // PRESENT | DEVICEINTERFACE
 if h==^uintptr(0){return out}
 defer destroy.Call(h)
 for i:=uintptr(0);;i++{
  d:=devInfo{};d.Size=uint32(unsafe.Sizeof(d))
  if r,_,_:=enumDev.Call(h,i,uintptr(unsafe.Pointer(&d)));r==0{break}
  var flags,problem uint32
  if r,_,_:=nodeStatus.Call(uintptr(unsafe.Pointer(&flags)),uintptr(unsafe.Pointer(&problem)),uintptr(d.Inst),0);r!=0||flags&0x8==0||flags&0x400!=0{continue}
  // Only an active interface counts; an installed but disabled devnode does not.
  id,e:=deviceID(h,&d);if e!=nil{continue}
  var n uint32
  if r,_,_:=listSize.Call(uintptr(unsafe.Pointer(&n)),uintptr(unsafe.Pointer(&g)),uintptr(unsafe.Pointer(w(id))),0);r!=0||n<2||n>65536{continue}
  buf:=make([]uint16,n)
  if r,_,_:=listPaths.Call(uintptr(unsafe.Pointer(&g)),uintptr(unsafe.Pointer(w(id))),uintptr(unsafe.Pointer(&buf[0])),uintptr(n),0);r!=0||len(strings16(buf))==0{continue}
  current:=d.Inst
  for depth:=0;depth<16;depth++{
   if idx,ok:=mscNodes[current];ok{out[idx]=append(out[idx],strings16(buf)...);break}
   var parent uint32
   if r,_,_:=nodeParent.Call(uintptr(unsafe.Pointer(&parent)),uintptr(current),0);r!=0||parent==current{break}
   current=parent
  }
 }
 return out
}
func paths(d Device)([]string,error){
 var result []string
 seen:=map[string]bool{}
 for _,s:=range append(append([]string{},d.GUIDs...),"{A5DCBF10-6530-11D2-901F-00C04FB951ED}"){
  var g guid
  r,_,_:=parseGUID.Call(uintptr(unsafe.Pointer(w(s))),uintptr(unsafe.Pointer(&g)));if r!=0{continue}
  for attempt:=0;attempt<2;attempt++ {
   var n uint32
   r,_,_:=listSize.Call(uintptr(unsafe.Pointer(&n)),uintptr(unsafe.Pointer(&g)),uintptr(unsafe.Pointer(w(d.Instance))),0)
   if r!=0||n<2||n>65536{break}
   b:=make([]uint16,n)
   r,_,_ = listPaths.Call(uintptr(unsafe.Pointer(&g)),uintptr(unsafe.Pointer(w(d.Instance))),uintptr(unsafe.Pointer(&b[0])),uintptr(n),0)
   if r==0{
    for _,p:=range strings16(b){if !seen[p]{result=append(result,p);seen[p]=true}}
    break
   }
   if r!=0x1a{break}
  }
 }
 if len(result)==0{return nil,fmt.Errorf("no WinUSB device interface registered")}
 return result,nil
}
type interfaceDescriptor struct{ Length,Type,Number,Alternate,Endpoints,Class,Subclass,Protocol,Index byte }
type pipeInfo struct{ Kind uint32; ID uint8; _ uint8; MaxPacket uint16; Interval uint8; _ [3]byte }
type Transport struct{ file syscall.Handle; h uintptr; in,out byte; descriptor interfaceDescriptor; inPacket,outPacket uint16 }
func Open(d Device)(*Transport,error){return openDevice(d,false,false)}
// OpenExclusive is used for operations that change SoC registers or SRAM.
func OpenExclusive(d Device)(*Transport,error){return openDevice(d,false,true)}
// OpenADB checks the actual interface descriptor before opening an ADB session;
// a generic Android setup class or a fastboot interface must never receive ADB messages.
func OpenADB(d Device)(*Transport,error){d.GUIDs=append(append([]string{},d.GUIDs...),ADBGUID);return openDevice(d,true,true)}
func openDevice(d Device, adb, exclusive bool)(*Transport,error){
 if !strings.EqualFold(d.Service,"WinUSB"){return nil,fmt.Errorf("WinUSB driver not active")}
 ps,e:=paths(d);if e!=nil{return nil,e}
 var last error
 for _,p:=range ps{
  t,e:=openPath(p,adb,exclusive);if e==nil{return t,nil};last=e
 }
 return nil,last
}
func openPath(path string,adb,exclusive bool)(*Transport,error){
 share:=uint32(3)
 if exclusive{share=0} // do not share active protocol operations with another host
 f,e:=syscall.CreateFile(w(path),0xc0000000,share,nil,3,0x40000000,0)
 if e!=nil{return nil,fmt.Errorf("CreateFile: %w",e)}
 t:=&Transport{file:f}
 r,_,e:=initialize.Call(uintptr(f),uintptr(unsafe.Pointer(&t.h)))
 if r==0{t.Close();return nil,fmt.Errorf("WinUsb_Initialize: %w",e)}
 var d interfaceDescriptor
 r,_,e=queryInterface.Call(t.h,0,uintptr(unsafe.Pointer(&d)))
 if r==0{t.Close();return nil,fmt.Errorf("WinUsb_QueryInterfaceSettings: %w",e)}
 t.descriptor=d
 if adb&&(d.Class!=0xff||d.Subclass!=0x42||d.Protocol!=1){t.Close();return nil,fmt.Errorf("USB interface is not ADB (FF/42/01)")}
 for i:=byte(0);i<d.Endpoints;i++{
  var p pipeInfo
  r,_,e=queryPipe.Call(t.h,0,uintptr(i),uintptr(unsafe.Pointer(&p)))
  if r==0{t.Close();return nil,fmt.Errorf("WinUsb_QueryPipe: %w",e)}
  if p.Kind==2{
   if p.ID&0x80!=0{
    if t.in!=0{t.Close();return nil,fmt.Errorf("multiple bulk IN endpoints")};t.in=p.ID;t.inPacket=p.MaxPacket
   }else{
    if t.out!=0{t.Close();return nil,fmt.Errorf("multiple bulk OUT endpoints")};t.out=p.ID;t.outPacket=p.MaxPacket
   }
  }
 }
 if t.in==0||t.out==0{t.Close();return nil,fmt.Errorf("missing bulk endpoints")}
 timeout:=uint32(1500)
 if adb{timeout=20000}
 for _,p:=range []byte{t.in,t.out}{
  r,_,e=setPolicy.Call(t.h,uintptr(p),3,4,uintptr(unsafe.Pointer(&timeout)))
  if r==0{t.Close();return nil,fmt.Errorf("WinUsb_SetPipePolicy: %w",e)}
 }
 if adb{
  terminate:=uint8(1)
  r,_,e=setPolicy.Call(t.h,uintptr(t.out),1,1,uintptr(unsafe.Pointer(&terminate))) // SHORT_PACKET_TERMINATE
  if r==0{t.Close();return nil,fmt.Errorf("WinUsb_SetPipePolicy SHORT_PACKET_TERMINATE: %w",e)}
 }
 return t,nil
}
func (t *Transport) Close(){
 if t.h!=0{free.Call(t.h);t.h=0}
 if t.file!=0&&t.file!=syscall.InvalidHandle{syscall.CloseHandle(t.file);t.file=0}
}
func (t *Transport) transfer(proc *syscall.LazyProc,pipe byte,b []byte)(int,error){
 if len(b)==0{return 0,nil}
 var n uint32
 r,_,e:=proc.Call(t.h,uintptr(pipe),uintptr(unsafe.Pointer(&b[0])),uintptr(len(b)),uintptr(unsafe.Pointer(&n)),0)
 if r==0{return int(n),fmt.Errorf("%s: %w",proc.Name,e)}
 if n==0||n>uint32(len(b)){return 0,io.ErrUnexpectedEOF}
 return int(n),nil
}
func (t *Transport) Read(b []byte)(int,error){return t.transfer(readPipe,t.in,b)}
func (t *Transport) Write(b []byte)(int,error){return t.transfer(writePipe,t.out,b)}

// SetTimeout changes the bulk-pipe timeout for a bounded native helper.
func(t *Transport) SetTimeout(ms uint32)error{
 for _,p:=range []byte{t.in,t.out}{
  r,_,e:=setPolicy.Call(t.h,uintptr(p),3,4,uintptr(unsafe.Pointer(&ms)))
  if r==0{return fmt.Errorf("WinUsb_SetPipePolicy: %w",e)}
 }
 return nil
}

// Only our private vendor interface, never the FEL/ADB transport.
func OpenBulk(d Device)(*Transport,error){
 if BulkSerial(d.Instance)==""{return nil,fmt.Errorf("not a Cinemood Bulk benchmark instance")}
 d.GUIDs=append(append([]string{},d.GUIDs...),BulkGUID)
 t,e:=OpenExclusive(d);if e!=nil{return nil,e}
 if t.descriptor.Class!=0xff||t.descriptor.Subclass!=0x51||t.descriptor.Protocol!=1||
 t.in!=0x81||t.out!=2||t.inPacket!=t.outPacket||(t.inPacket!=64&&t.inPacket!=512){
  t.Close();return nil,fmt.Errorf("unexpected Bulk interface/endpoint descriptors")
 }
 return t,nil
}
func(t *Transport) PacketSize()uint16{return t.inPacket}
// WINUSB_SETUP_PACKET passed by value (8-byte struct in a single register on Windows x64).
func(t *Transport) BulkControl(typ,request byte,value,index uint16,b []byte)error{
 if unsafe.Sizeof(uintptr(0))!=8||t.descriptor.Class!=0xff||t.descriptor.Subclass!=0x51||t.descriptor.Protocol!=1||len(b)>65535{return fmt.Errorf("unsupported Bulk control transport")}
 packet:=uint64(typ)|uint64(request)<<8|uint64(value)<<16|uint64(index)<<32|uint64(len(b))<<48
 var ptr uintptr;if len(b)>0{ptr=uintptr(unsafe.Pointer(&b[0]))}
 var n uint32
 r,_,e:=controlTransfer.Call(t.h,uintptr(packet),ptr,uintptr(len(b)),uintptr(unsafe.Pointer(&n)),0)
 runtime.KeepAlive(b)
 if r==0{return fmt.Errorf("WinUsb_ControlTransfer %02X: %w",request,e)}
 if n!=uint32(len(b)){return fmt.Errorf("short control response: %d / %d",n,len(b))}
 return nil
}
