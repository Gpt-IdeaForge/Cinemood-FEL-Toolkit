package winusb

import "strings"

// Classification uses the USB identity and interface evidence, never driver
// display names alone to identify an Allwinner target.
const MSCID = "USB\\VID_1209&PID_0001"
// Test PID is shared; require the full per-session CFT serial syntax.
func MSCSerial(instance string)string{
 parts:=strings.Split(strings.ToUpper(instance),"\\")
 if len(parts)!=3{return ""}
 if !(parts[0]=="USB"&&parts[1]=="VID_1209&PID_0001"||mscDiskIdentity(instance)){return ""}
 serial:=strings.TrimSuffix(parts[2],"&0")
 if len(serial)!=19||!strings.HasPrefix(serial,"CFT"){return ""}
 for _,c:=range serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return ""}}
 return serial
}
// SCSI INQUIRY: exact vendor/product, not just a generic disk or shared PID.
func mscDiskIdentity(instance string)bool{
 parts:=strings.Split(strings.ToUpper(instance),"\\")
 if len(parts)!=3||(parts[0]!="USBSTOR"&&parts[0]!="SCSI"){return false}
 id:=strings.Split(parts[1],"&")
 if len(id)!=4||id[0]!="DISK"||!strings.HasPrefix(id[1],"VEN_")||!strings.HasPrefix(id[2],"PROD_")||!strings.HasPrefix(id[3],"REV_")||len(id[3])<=4{return false}
 vendor:=strings.TrimRight(strings.TrimPrefix(id[1],"VEN_"),"_ ")
 product:=strings.TrimRight(strings.TrimPrefix(id[2],"PROD_"),"_ ")
 return (vendor=="FORGE"||vendor=="IDEAFORG")&&product=="CINEMOOD_SD_RO"
}
const MSCVerifiedKey="CFT-VERIFIED-DISK"
const FELID = "USB\\VID_1F3A&PID_EFE8"
const ADBGUID = "{F72FE0D4-CBCB-407D-8814-9ED673D0DD6B}"
const AndroidClassGUID = "{3F966BD9-FA04-4EC5-991C-D326973B5128}"

type Device struct {
 Instance, Service, Name string
 HardwareID string
 GUIDs []string
 Problem uint32
 StatusKnown, Started bool
 MSCVerified bool
 MSCKey string
}
type Inventory struct { FEL, ADB, MSC, MSCCandidates, Unknown []Device }
type usbEvidence struct {
 instance, name, class, classGUID string
 hardware, compatible []string
 adbInterface bool
 problem uint32
}
func idsMatch(ids []string,prefix string)bool{
 prefix=strings.ToUpper(prefix)
 for _,s:=range ids{
  s=strings.ToUpper(s)
  if s==prefix||strings.HasPrefix(s,prefix+"&")||strings.HasPrefix(s,prefix+"\\"){return true}
 }
 return false
}
func classify(e usbEvidence) string {
 ids:=append(append([]string{},e.hardware...),e.instance)
 if idsMatch(ids,FELID){return "fel"}
 if idsMatch(ids,MSCID)&&MSCSerial(e.instance)!=""{return "msc"}
 // USB descriptor class FF/42/01 is ADB. FF/42/03 is fastboot, not ADB.
 name:=strings.ToUpper(e.name)
 if idsMatch(e.compatible,"USB\\CLASS_FF&SUBCLASS_42&PROT_03")||
 strings.Contains(name,"FASTBOOT")||strings.Contains(name,"BOOTLOADER"){
  if e.problem!=0{return "unknown"};return ""
 }
 isUSB:=strings.HasPrefix(strings.ToUpper(e.instance),"USB\\")
 if !isUSB{return ""}
 adbClass:=strings.EqualFold(e.classGUID,AndroidClassGUID)||strings.EqualFold(e.class,"AndroidUsbDeviceClass")
 if idsMatch(e.compatible,"USB\\CLASS_FF&SUBCLASS_42&PROT_01")||
 idsMatch(e.compatible,"USB\\MS_COMP_ADB")||
 e.adbInterface||strings.Contains(name," ADB")||strings.HasPrefix(name,"ADB")||
 strings.Contains(name,"ANDROID DEBUG BRIDGE")||adbClass {
  return "adb"
 }
 if e.problem!=0{return "unknown"}
 return ""
}
