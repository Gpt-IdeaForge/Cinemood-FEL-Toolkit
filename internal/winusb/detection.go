package winusb

import ("strings"; "fmt")

// Classification uses the USB identity and interface evidence, never driver
// display names alone to identify an Allwinner target.
const USBTestID = "USB\\VID_1209&PID_0001"
// Match the private-testing VID/PID only with the exact test serial prefix.
func USBTestSerial(instance string)string{
 parts:=strings.Split(strings.ToUpper(instance),"\\")
 if len(parts)!=3||parts[0]!="USB"||parts[1]!="VID_1209&PID_0001"{return ""}
 serial:=parts[2]
 if len(serial)!=19||!strings.HasPrefix(serial,"C4T"){return ""}
 for _,c:=range serial[3:]{if !(c>='0'&&c<='9'||c>='A'&&c<='F'){return ""}}
 return serial
}
const BulkID = "USB\\VID_1209&PID_0002"
const BulkGUID = "{7505B6E9-9681-4DFF-A85B-0A84D4C10DA2}"
func BulkSerial(instance string)string{
 parts:=strings.Split(strings.ToUpper(instance),"\\")
 if len(parts)!=3||parts[0]!="USB"||parts[1]!="VID_1209&PID_0002"{return ""}
 return USBTestSerial("USB\\VID_1209&PID_0001\\"+parts[2])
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
type Inventory struct { FEL, ADB, Unknown, USBTest, Bulk []Device }
// A confirmed ejected PnP node can remain present briefly during FEL
// re-enumeration. Never ignore a started device or unknown node status.
func ConfirmedEjectedMSC(d Device)bool{return d.StatusKnown&&!d.Started&&d.Problem==47}
func ConflictingMSC(inv Inventory)bool{
 for _,d:=range inv.USBTest{if len(inv.FEL)+len(inv.Bulk)!=1||!ConfirmedEjectedMSC(d){return true}}
 return false
}
func ejectTarget(inv Inventory,instance string)(Device,error){
 if USBTestSerial(instance)==""||len(inv.USBTest)!=1||len(inv.FEL)!=0||len(inv.Bulk)!=0{return Device{},fmt.Errorf("no unique Cinemood USB disk selected")}
 d:=inv.USBTest[0]
 if !strings.EqualFold(d.Instance,instance)||!d.StatusKnown||!d.Started||d.Problem!=0||!strings.EqualFold(d.Service,"USBSTOR"){return Device{},fmt.Errorf("selected Cinemood USB disk is no longer active")}
 return d,nil
}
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
 if USBTestSerial(e.instance)!=""{return "usbtest"}
 if BulkSerial(e.instance)!=""{return "bulk"}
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
