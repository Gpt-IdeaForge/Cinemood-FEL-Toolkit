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

func TestUSBTestIdentity(t *testing.T){
 id:="USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF"
 if USBTestSerial(id)!="C4T0123456789ABCDEF"||classify(usbEvidence{instance:id})!="usbtest"{t.Fatal("test USB not recognized")}
 for _,bad:=range []string{"USB\\VID_1209&PID_0001\\CFT0123456789ABCDEF","USB\\VID_9999&PID_0001\\C4T0123456789ABCDEF","USB\\VID_1209&PID_0001\\C4T0123456789ABCDEG"}{
  if USBTestSerial(bad)!=""||classify(usbEvidence{instance:bad})=="usbtest"{t.Fatal("unrelated device matched")}
 }
}

func TestBulkIdentity(t *testing.T){
 good:="USB\\VID_1209&PID_0002\\C4T0123456789ABCDEF"
 if BulkSerial(good)==""||classify(usbEvidence{instance:good,problem:28})!="bulk"{t.Fatal("Bulk interface not recognized without driver")}
 if BulkSerial("USB\\VID_1209&PID_0002\\OTHER")!=""||BulkSerial("USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF")!=""{t.Fatal("unrelated device classified as Bulk")}
}
