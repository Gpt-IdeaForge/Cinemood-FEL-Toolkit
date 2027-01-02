package winusb

import (
 "encoding/binary"
 "errors"
 "fmt"
 "sort"
 "strings"
 "syscall"
 "unsafe"
)

var (
 diskKernel=syscall.NewLazyDLL("kernel32.dll")
 findFirstVolume=diskKernel.NewProc("FindFirstVolumeW")
 findNextVolume=diskKernel.NewProc("FindNextVolumeW")
 findVolumeClose=diskKernel.NewProc("FindVolumeClose")
 getDriveType=diskKernel.NewProc("GetDriveTypeW")
)
const (
 ioDiskNumber=0x002d1080
 ioDiskIsWritable=0x00070024 // IOCTL_DISK_IS_WRITABLE
 ioExtents=0x00560000
 ioSCSI=0x0004d004
 fsLock=0x00090018
 fsDismount=0x00090020
)
func diskOpen(path string,access,share uint32)(syscall.Handle,error){
 h,e:=syscall.CreateFile(w(path),access,share,nil,3,0,0)
 if e!=nil{return syscall.InvalidHandle,fmt.Errorf("open %s: %w",path,e)}
 return h,nil
}
func ioctl(h syscall.Handle,code uint32,in,out []byte)(uint32,error){
 var ip,op *byte;var n uint32
 if len(in)>0{ip=&in[0]};if len(out)>0{op=&out[0]}
 e:=syscall.DeviceIoControl(h,code,ip,uint32(len(in)),op,uint32(len(out)),&n,nil)
 return n,e
}
func diskNumber(h syscall.Handle)(uint32,error){
 b:=make([]byte,12);n,e:=ioctl(h,ioDiskNumber,nil,b)
 if e!=nil{return 0,e}
 if n<12||binary.LittleEndian.Uint32(b)!=7{return 0,fmt.Errorf("not a physical disk")}
 return binary.LittleEndian.Uint32(b[4:]),nil
}
func currentExitTarget(instance,location string)(Device,error){
 inv,e:=Scan();if e!=nil{return Device{},e}
 d,e:=ejectTarget(inv,instance);if e!=nil{return Device{},e}
 if !SamePort(d.Location,location)||!SupportsMSCExit(d.HardwareID)||len(d.DiskPaths)!=1{
  return Device{},fmt.Errorf("exact supported MSC disk interface/location not confirmed; use Windows removal and Right")
 }
 return d,nil
}
// Only volume GUID paths, never drive letters. Resolve each to its actual
// physical extents before taking write access or locking. Unknown ownership
// is a refusal, not permission to dismount another disk.
func volumeNames()([]string,error){
 var b [1024]uint16
 h,_,e:=findFirstVolume.Call(uintptr(unsafe.Pointer(&b[0])),uintptr(len(b)))
 if h==^uintptr(0){return nil,fmt.Errorf("FindFirstVolume: %w",e)}
 defer findVolumeClose.Call(h)
 var names []string
 for{
  s:=syscall.UTF16ToString(b[:])
  if !strings.HasPrefix(s,"\\\\?\\Volume{")||!strings.HasSuffix(s,"}\\"){return nil,fmt.Errorf("unexpected volume name")}
  names=append(names,s)
  if len(names)>4096{return nil,fmt.Errorf("too many volumes")}
  r,_,e:=findNextVolume.Call(h,uintptr(unsafe.Pointer(&b[0])),uintptr(len(b)))
  if r==0{if e==syscall.Errno(18){break};return nil,fmt.Errorf("FindNextVolume: %w",e)}
 }
 sort.Strings(names);return names,nil
}
func volumeOnDisk(h syscall.Handle,number uint32)(bool,error){
 // x64 DISK_EXTENT is 24 bytes and the first extent starts at offset 8.
 b:=make([]byte,8+24*256);n,e:=ioctl(h,ioExtents,nil,b)
 if e!=nil{return false,e}
 if n<8{return false,fmt.Errorf("truncated disk extents")}
 count:=binary.LittleEndian.Uint32(b)
 if count==0||count>256||n<8+24*count{return false,fmt.Errorf("invalid disk extents")}
 var target,other bool
 for i:=uint32(0);i<count;i++{
  if binary.LittleEndian.Uint32(b[8+24*i:])==number{target=true}else{other=true}
 }
 if target&&other{return false,fmt.Errorf("volume spans target and another physical disk; refused")}
 return target,nil
}
func targetVolumes(number uint32)([]string,error){
 names,e:=volumeNames();if e!=nil{return nil,e}
 var target []string
 for _,name:=range names{
  // CD-ROM and network volumes cannot belong to this direct-access disk.
  t,_,_:=getDriveType.Call(uintptr(unsafe.Pointer(w(name))))
  if t==4||t==5{continue}
  path:=strings.TrimSuffix(name,"\\")
  h,e:=diskOpen(path,0,3)
  if e!=nil{return nil,e}
  match,e:=volumeOnDisk(h,number)
  syscall.CloseHandle(h)
  if e!=nil{return nil,fmt.Errorf("cannot verify volume ownership %s: %w",name,e)}
  if match{target=append(target,path)}
 }
 return target,nil
}
type scsiPass struct{
 Length uint16
 Status,PathID,TargetID,Lun,CDBLength,SenseLength,DataIn uint8
 TransferLength,Timeout uint32
 DataOffset uintptr
 SenseOffset uint32
 CDB [16]byte
}
type scsiPacket struct{ Pass scsiPass; Sense [32]byte; Data [16]byte }
func scsiCommand(h syscall.Handle,cdb []byte)error{return scsiTransfer(h,cdb,nil)}
func scsiTransfer(h syscall.Handle,cdb,data []byte)error{
 if len(data)>16||len(cdb)>16||len(cdb)==0{return fmt.Errorf("invalid CDB length")}
 var p scsiPacket
 if unsafe.Sizeof(p.Pass)!=56{return fmt.Errorf("unexpected SCSI_PASS_THROUGH layout")}
 p.Pass.Length=uint16(unsafe.Sizeof(p.Pass));p.Pass.CDBLength=uint8(len(cdb));p.Pass.SenseLength=32;p.Pass.DataIn=2
 p.Pass.Timeout=45;p.Pass.SenseOffset=uint32(unsafe.Offsetof(p.Sense));copy(p.Pass.CDB[:],cdb)
 if len(data)>0{p.Pass.DataIn=1;p.Pass.TransferLength=uint32(len(data));p.Pass.DataOffset=unsafe.Offsetof(p.Data)}
 raw:=unsafe.Slice((*byte)(unsafe.Pointer(&p)),int(unsafe.Sizeof(p)))
 if len(data)==0{raw=raw[:int(unsafe.Offsetof(p.Data))]}
 n,e:=ioctl(h,ioSCSI,raw,raw)
 if e!=nil{return fmt.Errorf("SCSI %02X: %w",cdb[0],e)}
 if n<uint32(unsafe.Sizeof(p.Pass)){return fmt.Errorf("SCSI %02X short response",cdb[0])}
 if p.Pass.Status!=0{return fmt.Errorf("SCSI %02X status %02X, sense % X",cdb[0],p.Pass.Status,p.Sense[:18])}
 if len(data)>0{if p.Pass.TransferLength!=uint32(len(data))||uintptr(n)<unsafe.Offsetof(p.Data)+uintptr(len(data)){return fmt.Errorf("short SCSI session response")};copy(data,p.Data[:len(data)])}
 return nil
}
// A hardware write-protect result is the only reason to omit flushes.
 // Failure to query the exact medium is not evidence that it is read-only.
func mediaReadOnly(e error)(bool,error){
 if e==nil{return false,nil}
 if errors.Is(e,syscall.Errno(19)){return true,nil} // ERROR_WRITE_PROTECT
 return false,fmt.Errorf("query disk write protection: %w",e)
}
// RequestMSCExit is explicit, never a generic PnP remove/reset. Perform OS
// volume locks/flush first, keep locks until the session-bound CDB returns.
// If a raw writer is still open, exclusive disk open must fail. No fallback
// to force, arbitrary volume dismount, or automatic retry after dispatch.
// sent=true means the terminal CDB was attempted; only FEL VERSION confirms.
func RequestMSCExit(instance,location string,expected [8]byte)(sent bool,err error){
 d,e:=currentExitTarget(instance,location);if e!=nil{return false,e}
 path:=d.DiskPaths[0]
 h,e:=diskOpen(path,0,3);if e!=nil{return false,e}
 number,e:=diskNumber(h);syscall.CloseHandle(h);if e!=nil{return false,fmt.Errorf("disk number: %w",e)}
 before,e:=volumeNames();if e!=nil{return false,e}
 names,e:=targetVolumes(number);if e!=nil{return false,e}
 // Acquire every lock before dismounting any volume. Locking flushes OS
 // caches and fails on open files; do not force dismount on failure.
 var volumes []syscall.Handle
 defer func(){for _,v:=range volumes{syscall.CloseHandle(v)}}()
 for _,name:=range names{
  v,e:=diskOpen(name,0xc0000000,3);if e!=nil{return false,e}
  volumes=append(volumes,v)
  ok,e:=volumeOnDisk(v,number);if e!=nil||!ok{return false,fmt.Errorf("volume identity changed: %v",e)}
  if _,e=ioctl(v,fsLock,nil,nil);e!=nil{return false,fmt.Errorf("volume busy / lock refused: %w",e)}
 }
 // Exclusive physical handle also refuses conflicting raw handles.
 disk,e:=diskOpen(path,0xc0000000,0);if e!=nil{return false,e}
 defer syscall.CloseHandle(disk)
 n,e:=diskNumber(disk);if e!=nil||n!=number{return false,fmt.Errorf("disk number changed: %v",e)}
 again,e:=currentExitTarget(instance,location);if e!=nil||!strings.EqualFold(again.DiskPaths[0],path){return false,fmt.Errorf("disk attachment changed: %v",e)}
 after,e:=volumeNames();if e!=nil||strings.Join(before,"|")!=strings.Join(after,"|"){return false,fmt.Errorf("volume topology changed: %v",e)}
 // Query the live cookie on the exclusive disk handle before dismount or
 // terminal dispatch. A retained launch cookie must match the current session.
 if !strings.EqualFold(again.HardwareID,d.HardwareID){return false,fmt.Errorf("MSC protocol revision changed")}
 var cdb [16]byte
 if IndependentMSCCookie(d.HardwareID){
  query:=MSCSessionQueryCDB();var response [12]byte
  if e=scsiTransfer(disk,query[:],response[:]);e!=nil{return false,e}
  cookie,x:=ParseSessionCookie(response[:]);if x!=nil{return false,x}
  if x=RequireSessionCookie(cookie,expected);x!=nil{return false,x}
  cdb,e=MSCExitCookieCDB(cookie)
 }else{
  if expected!=([8]byte{}){return false,fmt.Errorf("MSC session protocol changed")}
  cdb,e=MSCExitCDB(d.Instance)
 }
 if e!=nil{return false,e}

 // The exclusive handle and verified attachment determine write protection,
 // not GUI options (which may belong to a previous session).
 _,e=ioctl(disk,ioDiskIsWritable,nil,nil)
 readOnly,e:=mediaReadOnly(e);if e!=nil{return false,e}
 for _,v:=range volumes{
  if !readOnly{if e=syscall.FlushFileBuffers(v);e!=nil{return false,fmt.Errorf("volume flush: %w",e)}}
  if _,e=ioctl(v,fsDismount,nil,nil);e!=nil{return false,fmt.Errorf("volume dismount: %w",e)}
 }
 // Explicitly flush the device even for a RAW/letterless target. Allow
 // medium removal only after the OS locks; standard STOP never resets it.
 if !readOnly{if e=scsiCommand(disk,[]byte{0x35,0,0,0,0,0,0,0,0,0});e!=nil{return false,e}}
 if e=scsiCommand(disk,[]byte{0x1e,0,0,0,0,0});e!=nil{return false,e}
 again,e=currentExitTarget(instance,location);if e!=nil||!strings.EqualFold(again.DiskPaths[0],path)||!strings.EqualFold(again.HardwareID,d.HardwareID){return false,fmt.Errorf("disk attachment changed before exit: %v",e)}
 return true,scsiCommand(disk,cdb[:])
}
