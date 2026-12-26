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
// Prefer the detailed list, but support servers that only expose the short list.
func List()([]Device,error){
 devices,e:=list("host:devices-l")
 if e==nil{return devices,nil}
 return list("host:devices")
}
func list(service string)([]Device,error){
 c,e:=connect();if e!=nil{return nil,e};defer c.Close()
 if e=request(c,service);e!=nil{return nil,e}
 if e=status(c);e!=nil{return nil,e}
 body,e:=payload(c);if e!=nil{return nil,e}
 return parseDevices(body),nil
}
// RebootEFEX uses the explicit serial selected by the user. The ADB server
// enforces connectivity and authorization; no model or vendor filter applies.
func RebootEFEX(serial string)(sent bool,err error){
 if serial==""{return false,fmt.Errorf("no ADB device selected")}
 c,e:=connect();if e!=nil{return false,e};defer c.Close()
 return reboot(c,serial)
}
func reboot(c io.ReadWriter,serial string)(sent bool,err error){
 if e:=request(c,"host:transport:"+serial);e!=nil{return false,e}
 if e:=status(c);e!=nil{return false,e}
 if e:=request(c,"reboot:efex");e!=nil{return false,e}
 return true,status(c)
}
