package winusb

import (
 "fmt"
 "syscall"
 "unsafe"
)

var locateNode=cfg.NewProc("CM_Locate_DevNodeW")
var requestEject=cfg.NewProc("CM_Request_Device_EjectW")

// RequestMSCEject uses Windows' normal PnP safe-removal path, never a forced
// dismount, port reset, raw SCSI command, or device disable. Windows can veto
// when a volume or another application is using the disk. Scope the request
// to the exact live USB parent instance, never select by drive letter/name.
func RequestMSCEject(instance string)error{
 inv,e:=Scan();if e!=nil{return e}
 d,e:=ejectTarget(inv,instance);if e!=nil{return e}
 var node uint32
 rc,_,_:=locateNode.Call(uintptr(unsafe.Pointer(&node)),uintptr(unsafe.Pointer(w(d.Instance))),0)
 if rc!=0{return fmt.Errorf("CM_Locate_DevNode: CONFIGRET 0x%X",rc)}
 var flags,problem uint32
 rc,_,_ = nodeStatus.Call(uintptr(unsafe.Pointer(&flags)),uintptr(unsafe.Pointer(&problem)),uintptr(node),0)
 if rc!=0||flags&0x8==0||flags&0x400!=0||problem!=0{return fmt.Errorf("MSC device no longer started; safe removal not requested")}
 var veto uint32
 var name [260]uint16
 rc,_,_=requestEject.Call(uintptr(node),uintptr(unsafe.Pointer(&veto)),uintptr(unsafe.Pointer(&name[0])),uintptr(len(name)),0)
 if rc!=0{return fmt.Errorf("Windows safe removal refused: CONFIGRET 0x%X, veto %d (%s)",rc,veto,syscall.UTF16ToString(name[:]))}
 return nil
}
