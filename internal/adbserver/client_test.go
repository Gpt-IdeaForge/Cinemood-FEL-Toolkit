package adbserver
import("bytes";"strings";"testing")
func TestParseAndSelect(t *testing.T){
 list:=parseDevices("abc device product:Cubic model:Cubic device:0001 transport_id:1\nxyz device product:phone model:Phone device:p\nemulator-5554 device product:Cubic model:Cubic device:0001\n192.168.0.3:5555 device product:Cubic model:Cubic device:0001\n")
 d,ok:=AuthorizedCubic(list);if !ok||d.Serial!="abc"{t.Fatalf("wrong target: %+v %v",d,ok)}
 list=append(list,Device{Serial:"another",State:"device",Product:"Cubic",Model:"Cubic",Device:"0001"})
 if _,ok=AuthorizedCubic(list);ok{t.Fatal("ambiguous Cubic accepted")}
 if _,ok=AuthorizedCubic(parseDevices("abc unauthorized\n"));ok{t.Fatal("unauthorized device accepted")}
}
func TestFraming(t *testing.T){
 var b bytes.Buffer
 if e:=request(&b,"host:devices-l");e!=nil||b.String()!="000ehost:devices-l"{t.Fatalf("%q %v",b.String(),e)}
 if e:=status(strings.NewReader("OKAY"));e!=nil{t.Fatal(e)}
 if e:=status(strings.NewReader("FAIL0004oops"));e==nil{t.Fatal("accepted FAIL")}
 if _,e:=payload(strings.NewReader("0008short"));e==nil{t.Fatal("accepted short response")}
}
