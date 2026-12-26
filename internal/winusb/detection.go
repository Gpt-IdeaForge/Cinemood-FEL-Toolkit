package winusb

import "strings"

// Classification uses the USB identity and interface evidence, never driver
// display names alone to identify an Allwinner target.
const MSCID = "USB\\VID_1209&PID_0001"
// Test PID is shared; require the full per-session CFT serial syntax.
func MSCSerial(instance string)string{
 parts:=strings.Split(strings.ToUpper(instance),"\\")
 if len(parts)!=3||parts[0]!="USB"||parts[1]!="VID_1209&PID_0001"||len(parts[2])!=19||!strings.HasPrefix(parts[2],"CFT"){return ""}
 for _,c:=range parts[2][3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return ""}}
 return parts[2]
}
const FELID = "USB\\VID_1F3A&PID_EFE8"
const ADBGUID = "{F72FE0D4-CBCB-407D-8814-9ED673D0DD6B}"
const AndroidClassGUID = "{3F966BD9-FA04-4EC5-991C-D326973B5128}"

type Device struct {
 Instance, Service, Name string
 HardwareID string
 GUIDs []string
 Problem uint32
 StatusKnown, Started bool
}
type Inventory struct { FEL, ADB, MSC, Unknown []Device }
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
