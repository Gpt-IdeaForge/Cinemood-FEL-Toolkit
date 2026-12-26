package adbserver
import("bytes";"strings";"testing")
func TestParseWithoutModelFilter(t *testing.T){
 list:=parseDevices("abc device\nxyz device product:other model:Cinemood-ONE device:p\nemulator-5554 device\n192.168.0.3:5555 device\nunauth unauthorized\noff offline\n")
 if len(list)!=6||list[0].Serial!="abc"||list[0].Model!=""||list[1].Model!="Cinemood-ONE"||list[4].State!="unauthorized"||list[5].State!="offline"{t.Fatalf("unexpected devices: %+v",list)}
}
type session struct{in,out bytes.Buffer}
func(s *session)Read(b []byte)(int,error){return s.in.Read(b)}
func(s *session)Write(b []byte)(int,error){return s.out.Write(b)}
func TestRebootSelectedSerial(t *testing.T){
 for _,serial:=range []string{"abc","emulator-5554","192.168.0.3:5555"}{
  s:=&session{};s.in.WriteString("OKAYOKAY")
  sent,e:=reboot(s,serial);if !sent||e!=nil{t.Fatalf("reboot failed: %v %v",sent,e)}
  var expected bytes.Buffer;request(&expected,"host:transport:"+serial);request(&expected,"reboot:efex")
  if s.out.String()!=expected.String(){t.Fatalf("incorrect target or request: %q",s.out.String())}
 }
}
func TestRebootTransportError(t *testing.T){
 s:=&session{};s.in.WriteString("FAIL0004oops")
 sent,e:=reboot(s,"abc");if sent||e==nil||strings.Contains(s.out.String(),"reboot:efex"){t.Fatalf("unexpected transport result: %v %v",sent,e)}
}
func TestFraming(t *testing.T){
 var b bytes.Buffer
 if e:=request(&b,"host:devices-l");e!=nil||b.String()!="000ehost:devices-l"{t.Fatalf("%q %v",b.String(),e)}
 if e:=status(strings.NewReader("OKAY"));e!=nil{t.Fatal(e)}
 if e:=status(strings.NewReader("FAIL0004oops"));e==nil{t.Fatal("accepted FAIL")}
 if _,e:=payload(strings.NewReader("0008short"));e==nil{t.Fatal("accepted short response")}
}
