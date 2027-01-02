package winusb

import ("strings"; "fmt"; "encoding/hex")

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
 Location string // canonical USB location path, not a drive letter
 DiskPresent bool // verified active descendant disk interface
 DiskPaths []string // enabled, correlated disk interface paths
 HardwareID string
 GUIDs []string
 Problem uint32
 StatusKnown, Started bool
}
type Inventory struct { FEL, ADB, Unknown, USBTest, Bulk []Device }
// A confirmed ejected PnP node can remain present briefly during FEL
// re-enumeration. Never ignore a started device or unknown node status.
func ConfirmedEjectedMSC(d Device)bool{return d.StatusKnown&&!d.Started&&d.Problem==47}
// A location path identifies a physical attachment, not the board itself.
func SamePort(a,b string)bool{return a!=""&&b!=""&&strings.EqualFold(a,b)}
func FELKey(d Device)string{return strings.ToUpper(d.Instance)+"|"+strings.ToUpper(d.Location)}
func ConflictingMSC(inv Inventory)bool{
 var target Device
 if len(inv.FEL)+len(inv.Bulk)==1{
  if len(inv.FEL)==1{target=inv.FEL[0]}else{target=inv.Bulk[0]}
 }
 for _,d:=range inv.USBTest{
  if !ConfirmedEjectedMSC(d)||!SamePort(d.Location,target.Location){return true}
 }
 return false
}
// All operations that can change SRAM/registers use the same unique-target check.
func SelectFEL(inv Inventory,key string)(Device,error){
 if len(inv.FEL)!=1||len(inv.Bulk)!=0||ConflictingMSC(inv){return Device{},fmt.Errorf("FEL connection ambiguous or unavailable")}
 d:=inv.FEL[0]
 if FELKey(d)!=key||!strings.EqualFold(d.Service,"WinUSB")||!d.StatusKnown||!d.Started||d.Problem!=0{return Device{},fmt.Errorf("selected FEL connection changed or is not started")}
 return d,nil
}
func SupportsMSCExit(hardwareID string)bool{
 return strings.EqualFold(hardwareID,USBTestID+"&REV_0703")||strings.EqualFold(hardwareID,USBTestID+"&REV_0704")||IndependentMSCCookie(hardwareID)
}
func IndependentMSCCookie(hardwareID string)bool{return strings.EqualFold(hardwareID,USBTestID+"&REV_0801")}
func IndependentBulkCookie(hardwareID string)bool{return strings.EqualFold(hardwareID,BulkID+"&REV_0801")}
func MSCSessionQueryCDB()[6]byte{return [6]byte{0xc1,'C','F','T',0,0}}
func ParseSessionCookie(response []byte)([8]byte,error){
 var cookie [8]byte
 if len(response)!=12||string(response[:4])!="CFT1"{return cookie,fmt.Errorf("invalid USB session response")}
 copy(cookie[:],response[4:])
 if cookie==([8]byte{}){return cookie,fmt.Errorf("zero USB session cookie")}
 return cookie,nil
}
func RequireSessionCookie(actual,expected [8]byte)error{
 if actual==([8]byte{})||(expected!=([8]byte{})&&actual!=expected){return fmt.Errorf("USB session changed; terminal command refused")}
 return nil
}
func MSCExitCookieCDB(cookie [8]byte)([16]byte,error){
 var c [16]byte
 if e:=RequireSessionCookie(cookie,[8]byte{});e!=nil{return c,e}
 c[0]=0xc0;copy(c[1:4],"CFT");copy(c[4:12],cookie[:]);copy(c[12:15],"FEL")
 return c,nil
}
// Legacy 0703/0704 only: their cookie was the random USB serial suffix.
func MSCExitCDB(instance string)([16]byte,error){
 var c [16]byte
 serial:=USBTestSerial(instance);if serial==""{return c,fmt.Errorf("invalid MSC session serial")}
 b,e:=hex.DecodeString(serial[3:]);if e!=nil||len(b)!=8{return c,fmt.Errorf("invalid MSC cookie")}
 var cookie [8]byte;copy(cookie[:],b);return MSCExitCookieCDB(cookie)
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
