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

func TestMSCEjectTargetAndFELReturn(t *testing.T){
 d:=Device{Instance:"USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF",Service:"USBSTOR",Started:true,StatusKnown:true,Location:"PORT-A"}
 inv:=Inventory{USBTest:[]Device{d}}
 if got,e:=ejectTarget(inv,d.Instance);e!=nil||got.Instance!=d.Instance{t.Fatalf("target %+v %v",got,e)}
 for _,bad:=range []Inventory{{},{USBTest:[]Device{d,d}},{USBTest:[]Device{d},FEL:[]Device{{}}},{USBTest:[]Device{d},Bulk:[]Device{{}}}}{
  if _,e:=ejectTarget(bad,d.Instance);e==nil{t.Fatal("ambiguous eject accepted")}
 }
 if _,e:=ejectTarget(inv,"USB\\VID_1209&PID_0001\\C4T1111111111111111");e==nil{t.Fatal("wrong serial accepted")}
 inv.FEL=[]Device{{Location:"PORT-A"}}
 if !ConflictingMSC(inv){t.Fatal("active MSC mistaken for stale node")}
 d.Problem=47;d.Started=false;inv.USBTest=[]Device{d}
 if !ConfirmedEjectedMSC(d)||ConflictingMSC(inv){t.Fatal("confirmed ejected node blocks FEL")}
 if _,e:=ejectTarget(Inventory{USBTest:[]Device{d}},d.Instance);e==nil{t.Fatal("inactive device ejected again")}
 d.StatusKnown=false;inv.USBTest=[]Device{d}
 if !ConflictingMSC(inv){t.Fatal("unconfirmed node ignored")}
}

func TestSelectFELAttachment(t *testing.T){
 d:=Device{Instance:"USB\\VID_1F3A&PID_EFE8\\A",Location:"PORT-A",Service:"WinUSB",Started:true,StatusKnown:true}
 key:=FELKey(d)
 inv:=Inventory{FEL:[]Device{d}}
 if _,e:=SelectFEL(inv,key);e!=nil{t.Fatal(e)}
 inv.USBTest=[]Device{{Instance:"USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF",Location:"PORT-A",Problem:47,StatusKnown:true}}
 if _,e:=SelectFEL(inv,key);e!=nil{t.Fatal(e)}
 inv.USBTest[0].Location="PORT-B"
 if _,e:=SelectFEL(inv,key);e==nil{t.Fatal("different ejected port ignored")}
 inv.USBTest[0].Location=""
 if _,e:=SelectFEL(inv,key);e==nil{t.Fatal("unknown ejected port ignored")}
 inv.USBTest=nil
 inv.FEL[0].Location="PORT-B"
 if _,e:=SelectFEL(inv,key);e==nil{t.Fatal("changed port accepted")}
 inv.FEL=[]Device{d,d}
 if _,e:=SelectFEL(inv,key);e==nil{t.Fatal("multiple FEL devices accepted")}
}

func TestMSCExitCDB(t *testing.T){
 c,e:=MSCExitCDB("USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF")
 want:=[16]byte{0xc0,'C','F','T',1,0x23,0x45,0x67,0x89,0xab,0xcd,0xef,'F','E','L',0}
 if e!=nil||c!=want{t.Fatalf("%x %v",c,e)}
 if _,e=MSCExitCDB("USB\\VID_1209&PID_0002\\C4T0123456789ABCDEF");e==nil{t.Fatal("Bulk exit CDB")}
 if !SupportsMSCExit("USB\\VID_1209&PID_0001&REV_0703")||!SupportsMSCExit("USB\\VID_1209&PID_0001&REV_0704")||SupportsMSCExit("USB\\VID_1209&PID_0001&REV_0505"){t.Fatal("protocol revision mismatch")}
}

func TestIndependentSessionCookie(t *testing.T){
 if !SupportsMSCExit(USBTestID+"&REV_0801")||!IndependentMSCCookie(USBTestID+"&REV_0801")||IndependentMSCCookie(USBTestID+"&REV_0704"){t.Fatal("revision separation")}
 q:=MSCSessionQueryCDB();if q!=([6]byte{0xc1,'C','F','T',0,0}){t.Fatal("query encoding")}
 cookie,e:=ParseSessionCookie([]byte{'C','F','T','1',9,8,7,6,5,4,3,2});if e!=nil{t.Fatal(e)}
 if e=RequireSessionCookie(cookie,[8]byte{});e!=nil{t.Fatal("restart cannot query live cookie")}
 stale:=cookie;stale[0]^=1
 if RequireSessionCookie(cookie,stale)==nil{t.Fatal("stale cookie accepted")}
 if RequireSessionCookie(cookie,cookie)!=nil{t.Fatal("matching cookie rejected")}
 c,e:=MSCExitCookieCDB(cookie);if e!=nil||c!=([16]byte{0xc0,'C','F','T',9,8,7,6,5,4,3,2,'F','E','L',0}){t.Fatal("terminal cookie wrong")}
 for _,bad:=range [][]byte{nil,[]byte("CFT10000000"),make([]byte,12),[]byte{'C','F','T','1',0,0,0,0,0,0,0,0}}{if _,e=ParseSessionCookie(bad);e==nil{t.Fatal("bad response accepted")}}
}
