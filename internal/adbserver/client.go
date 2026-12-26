// Package adbserver speaks only to an already-running local ADB server.
// No external executable is started, no ADB keys are read, and authorization is not bypassed.
package adbserver

import (
 "fmt"
 "io"
 "net"
 "strconv"
 "strings"
 "time"
)
const address="127.0.0.1:5037"
type Device struct {
 Serial,State,Product,Model,Device,USB string
}
func (d Device) Cubic()bool{
 return strings.EqualFold(d.Model,"Cubic")&&strings.EqualFold(d.Product,"Cubic")&&d.Device=="0001"
}
func (d Device) LocalCandidate()bool{
 // Do not mistake TCP/network or emulator transports for a USB projector.
 return d.Serial!=""&&!strings.ContainsAny(d.Serial,": \r\n\t")&&!strings.HasPrefix(d.Serial,"emulator-")&&!strings.Contains(d.Serial,"._adb")&&!strings.HasSuffix(d.Serial,".local")
}
func parseDevices(body string)[]Device{
 var out []Device
 for _,line:=range strings.Split(body,"\n"){
  f:=strings.Fields(line);if len(f)<2{continue}
  d:=Device{Serial:f[0],State:f[1]}
  for _,p:=range f[2:]{
   k,v,ok:=strings.Cut(p,":");if !ok{continue}
   switch k{case "product":d.Product=v;case "model":d.Model=v;case "device":d.Device=v;case "usb":d.USB=v}
  }
  out=append(out,d)
 }
 return out
}
func connect()(net.Conn,error){
 c,e:=net.DialTimeout("tcp",address,250*time.Millisecond)
 if e==nil{e=c.SetDeadline(time.Now().Add(1500*time.Millisecond));if e!=nil{c.Close()}}
 return c,e
}
func writeAll(w io.Writer,b []byte)error{
 for len(b)>0{n,e:=w.Write(b);if e!=nil{return e};if n<=0||n>len(b){return io.ErrShortWrite};b=b[n:]}
 return nil
}
func request(w io.Writer, service string)error{
 if len(service)>0xffff{return fmt.Errorf("ADB request too long")}
 return writeAll(w,[]byte(fmt.Sprintf("%04x%s",len(service),service)))
}
func payload(r io.Reader)(string,error){
 var raw [4]byte
 if _,e:=io.ReadFull(r,raw[:]);e!=nil{return "",e}
 n,e:=strconv.ParseUint(string(raw[:]),16,16);if e!=nil{return "",fmt.Errorf("invalid ADB length: %w",e)}
 b:=make([]byte,n);_,e=io.ReadFull(r,b);return string(b),e
}
func status(r io.Reader)error{
 var b [4]byte
 if _,e:=io.ReadFull(r,b[:]);e!=nil{return e}
 switch string(b[:]){
 case "OKAY":return nil
 case "FAIL":s,e:=payload(r);if e!=nil{return e};return fmt.Errorf("ADB: %s",s)
 default:return fmt.Errorf("invalid ADB status: %q",b)
 }
}
func List()([]Device,error){
 c,e:=connect();if e!=nil{return nil,e};defer c.Close()
 if e=request(c,"host:devices-l");e!=nil{return nil,e}
 if e=status(c);e!=nil{return nil,e}
 body,e:=payload(c);if e!=nil{return nil,e}
 return parseDevices(body),nil
}
// AuthorizedCubic returns a uniquely identified, already authorized local
// projector only. A server may also contain unrelated phones or emulators.
func AuthorizedCubic(devices []Device)(Device,bool){
 var found Device
 n:=0
 for _,d:=range devices{if d.LocalCandidate()&&d.Cubic(){found=d;n++}}
 return found,n==1&&found.State=="device"
}
// RebootEFEX must only be invoked after explicit user confirmation. Refresh
// the list and recheck identity; never select the first Android transport.
func RebootEFEX(serial string)(sent bool,err error){
 devs,e:=List();if e!=nil{return false,e}
 d,ok:=AuthorizedCubic(devs)
 if !ok||d.Serial!=serial{return false,fmt.Errorf("the authorized Cubic target is no longer unique")}
 c,e:=connect();if e!=nil{return false,e};defer c.Close()
 if e=request(c,"host:transport:"+d.Serial);e!=nil{return false,e}
 if e=status(c);e!=nil{return false,e}
 if e=request(c,"reboot:efex");e!=nil{return false,e}
 return true,status(c)
}
