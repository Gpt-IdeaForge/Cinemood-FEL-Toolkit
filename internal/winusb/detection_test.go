package winusb
import "testing"
func TestClassify(t *testing.T){
 for _,c:=range []struct{name string;e usbEvidence;expect string}{
  {"fel hardware",usbEvidence{hardware:[]string{"USB\\VID_1F3A&PID_EFE8&REV_0001"},problem:28},"fel"},
  {"fel instance only",usbEvidence{instance:"USB\\VID_1F3A&PID_EFE8\\ABC"},"fel"},
  {"other allwinner",usbEvidence{instance:"USB\\VID_1F3A&PID_EFE9\\ABC"},""},
  {"adb descriptor",usbEvidence{instance:"USB\\VID_1234&PID_5678&MI_01\\X",compatible:[]string{"USB\\Class_ff&SubClass_42&Prot_01"}},"adb"},
  {"adb interface",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",adbInterface:true},"adb"},
  {"adb setup class",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",classGUID:AndroidClassGUID},"adb"},
  {"adb name",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",name:"Android Composite ADB Interface"},"adb"},
  {"adb absent driver",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",compatible:[]string{"USB\\MS_COMP_ADB"},problem:28},"adb"},
  {"fastboot",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",adbInterface:true,name:"Android Bootloader Interface"},""},
  {"other missing driver",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",problem:28},"unknown"},
  {"descriptor failure",usbEvidence{instance:"USB\\VID_0000&PID_0002\\X",problem:43},"unknown"},
  {"generic USB",usbEvidence{instance:"USB\\VID_1234&PID_5678\\X",name:"USB Composite Device"},""},
  {"not USB",usbEvidence{instance:"PCI\\VEN_1234&DEV_5678\\X",problem:28,name:"ADB"},""},
 }{t.Run(c.name,func(t *testing.T){if got:=classify(c.e);got!=c.expect{t.Errorf("got %q want %q",got,c.expect)}})}
}

func TestMassStorageTestIdentity(t *testing.T){
 good:="USB\\VID_1209&PID_0001\\CFT0123456789ABCDEF"
 if MSCSerial(good)!="CFT0123456789ABCDEF"||classify(usbEvidence{instance:good})!="msc"{t.Fatal("CFT USB disk not detected")}
 for _,bad:=range []string{"USB\\VID_1209&PID_0001\\OTHER","USB\\VID_1209&PID_0001\\CFT0123456789ABCDEG","USB\\VID_1209&PID_0002\\CFT0123456789ABCDEF"}{
  if MSCSerial(bad)!=""||classify(usbEvidence{instance:bad})=="msc"{t.Fatal("unrelated device classified as CFT disk")}
 }
}

func TestMassStorageDiskIdentity(t *testing.T){
 good:="USBSTOR\\DISK&VEN_IDEAFORG&PROD_CINEMOOD_SD_RO__&REV_0001\\CFT0123456789ABCDEF&0"
 if !mscDiskIdentity(good)||MSCSerial(good)!="CFT0123456789ABCDEF"{t.Fatal("CFT USBSTOR disk not detected")}
 for _,vendor:=range []string{"FORGE","FORGE___"}{
  id:="USBSTOR\\DISK&VEN_"+vendor+"&PROD_CINEMOOD_SD_RO__&REV_0001\\CFT0123456789ABCDEF&0"
  if !mscDiskIdentity(id)||MSCSerial(id)!="CFT0123456789ABCDEF"{t.Fatal("Forge disk not detected")}
 }
 for _,bad:=range []string{"USBSTOR\\DISK&VEN_OTHER&PROD_CINEMOOD_SD_RO&REV_0001\\CFT0123456789ABCDEF&0","USBSTOR\\DISK&VEN_IDEAFORG&PROD_CINEMOOD_SD_ROGUE&REV_0001\\CFT0123456789ABCDEF&0"}{
  if mscDiskIdentity(bad)||MSCSerial(bad)!=""{t.Fatal("unrelated disk accepted")}
 }
}
