// Package adbwire implements the narrowly scoped legacy ADB USB handshake and
// reboot service. It never bypasses Android authorization or runs arbitrary shell commands.
package adbwire

import (
 "crypto"
 "crypto/rand"
 "crypto/rsa"
 "encoding/base64"
 "encoding/binary"
 "fmt"
 "io"
 "math/big"
 "strings"
)
const (
 cnxn uint32=0x4e584e43
 auth uint32=0x48545541
 open uint32=0x4e45504f
 okay uint32=0x59414b4f
 clse uint32=0x45534c43
 version uint32=0x01000000
 maxData uint32=4096
)
type packet struct{cmd,a0,a1 uint32; data []byte}
func checksum(data []byte)uint32{var sum uint32;for _,b:=range data{sum+=uint32(b)};return sum}
func writeAll(w io.Writer,b []byte)error{
 for len(b)>0{n,e:=w.Write(b);if e!=nil{return e};if n<=0||n>len(b){return io.ErrShortWrite};b=b[n:]}
 return nil
}
func send(w io.Writer,p packet)error{
 if uint32(len(p.data))>maxData{return fmt.Errorf("ADB message exceeds legacy payload limit")}
 h:=make([]byte,24)
 for i,v:=range []uint32{p.cmd,p.a0,p.a1,uint32(len(p.data)),checksum(p.data),p.cmd^0xffffffff}{binary.LittleEndian.PutUint32(h[i*4:],v)}
 // ADB USB messages have separate header and data transfers.
 if e:=writeAll(w,h);e!=nil{return e}
 return writeAll(w,p.data)
}
func receive(r io.Reader)(packet,error){
 var p packet
 h:=make([]byte,24)
 if _,e:=io.ReadFull(r,h);e!=nil{return p,e}
 p.cmd=binary.LittleEndian.Uint32(h)
 p.a0=binary.LittleEndian.Uint32(h[4:]);p.a1=binary.LittleEndian.Uint32(h[8:])
 n:=binary.LittleEndian.Uint32(h[12:])
 if p.cmd^0xffffffff!=binary.LittleEndian.Uint32(h[20:])||n>maxData{return p,fmt.Errorf("invalid ADB packet header")}
 p.data=make([]byte,n)
 if _,e:=io.ReadFull(r,p.data);e!=nil{return p,e}
 if checksum(p.data)!=binary.LittleEndian.Uint32(h[16:]){return p,fmt.Errorf("invalid ADB packet checksum")}
 return p,nil
}
func little(dst []byte,n *big.Int){
 src:=n.Bytes();for i:=0;i<len(src)&&i<len(dst);i++{dst[i]=src[len(src)-1-i]}
}
// Android uses a fixed 2048-bit RSA public-key structure with Montgomery
// precomputation, followed by a human-readable label and a NUL terminator.
func publicKey(k *rsa.PrivateKey)([]byte,error){
 if k.N.BitLen()!=2048||k.E!=65537{return nil,fmt.Errorf("unsupported ADB RSA key")}
 b:=make([]byte,524)
 binary.LittleEndian.PutUint32(b,64)
 two32:=new(big.Int).Lsh(big.NewInt(1),32)
 inv:=new(big.Int).ModInverse(new(big.Int).Mod(k.N,two32),two32)
 if inv==nil{return nil,fmt.Errorf("invalid RSA modulus")}
 negInv:=new(big.Int).Neg(inv);negInv.Mod(negInv,two32)
 binary.LittleEndian.PutUint32(b[4:],uint32(negInv.Uint64()))
 little(b[8:264],k.N)
 rr:=new(big.Int).Mod(new(big.Int).Lsh(big.NewInt(1),4096),k.N)
 little(b[264:520],rr)
 binary.LittleEndian.PutUint32(b[520:],uint32(k.E))
 return []byte(base64.StdEncoding.EncodeToString(b)+" Cinemood-FEL-Toolkit\x00"),nil
}
func cubicBanner(raw []byte)bool{
 s:=strings.TrimRight(string(raw),"\x00")
 fields:=strings.SplitN(s,":",3)
 if len(fields)!=3||fields[0]!="device"{return false}
 props:=map[string]string{}
 for _,p:=range strings.Split(fields[2],";"){k,v,ok:=strings.Cut(p,"=");if ok{props[k]=v}}
 return strings.EqualFold(props["ro.product.name"],"Cubic")&&strings.EqualFold(props["ro.product.model"],"Cubic")&&props["ro.product.device"]=="0001"
}
// RebootEFEX establishes an authorized USB session, verifies the device banner,
// then opens exactly the fixed reboot:efex service. sent means the request was
// dispatched (not that the projector actually entered FEL).
func RebootEFEX(rw io.ReadWriter,key func()(*rsa.PrivateKey,error))(sent bool,err error){
 if e:=send(rw,packet{cnxn,version,maxData,[]byte("host::\x00")});e!=nil{return false,fmt.Errorf("ADB connect: %w",e)}
 var private *rsa.PrivateKey
 tries:=0
 for {
  p,e:=receive(rw)
  if e!=nil{
   if tries>=2{return false,fmt.Errorf("ADB authorization was not confirmed on the projector: %w",e)}
   return false,fmt.Errorf("ADB handshake: %w",e)
  }
  switch p.cmd{
  case cnxn:
   if p.a0!=version||p.a1<maxData{return false,fmt.Errorf("unsupported ADB protocol 0x%08x / maxdata %d",p.a0,p.a1)}
   if !cubicBanner(p.data){return false,fmt.Errorf("ADB identification did not confirm a Cubic projector; reboot was not sent")}
   if e=send(rw,packet{open,1,0,[]byte("reboot:efex\x00")});e!=nil{return false,fmt.Errorf("ADB reboot request: %w",e)}
   reply,e:=receive(rw)
   if e!=nil{return true,fmt.Errorf("ADB reboot acknowledgment: %w",e)}
   if reply.cmd!=okay||reply.a1!=1||reply.a0==0{return true,fmt.Errorf("ADB reboot service did not acknowledge the request")}
   return true,nil
  case auth:
   if p.a0!=1||p.a1!=0||len(p.data)!=20||tries>=2{return false,fmt.Errorf("ADB authorization required or unsupported")}
   if private==nil{if key==nil{return false,fmt.Errorf("ADB authorization required")};private,e=key();if e!=nil{return false,e};if private==nil{return false,fmt.Errorf("ADB authentication key unavailable")}}
   var data []byte
   var kind uint32
   if tries==0{kind=2;data,e=rsa.SignPKCS1v15(rand.Reader,private,crypto.SHA1,p.data)}else{kind=3;data,e=publicKey(private)}
   if e!=nil{return false,e}
   if e=send(rw,packet{auth,kind,0,data});e!=nil{return false,e};tries++
  default:return false,fmt.Errorf("unexpected ADB handshake packet 0x%08x",p.cmd)
  }
 }
}
