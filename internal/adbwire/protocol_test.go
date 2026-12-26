package adbwire
import(
 "bytes"
 "crypto"
 "crypto/rand"
 "crypto/rsa"
 "encoding/base64"
 "encoding/binary"
 "math/big"
 "strings"
 "testing"
)
type transcript struct{input,output bytes.Buffer}
func(t *transcript)Read(b []byte)(int,error){return t.input.Read(b)}
func(t *transcript)Write(b []byte)(int,error){return t.output.Write(b)}
const banner="device::ro.product.name=Cubic;ro.product.model=Cubic;ro.product.device=0001;\x00"
func TestRebootCubic(t *testing.T){
 m:=&transcript{};send(&m.input,packet{cnxn,version,maxData,[]byte(banner)});send(&m.input,packet{okay,9,1,nil})
 sent,e:=RebootEFEX(m,nil);if !sent||e!=nil{t.Fatalf("%v %v",sent,e)}
 p,e:=receive(&m.output);if e!=nil||p.cmd!=cnxn{t.Fatalf("bad connect %v",e)}
 p,e=receive(&m.output);if e!=nil||p.cmd!=open||string(p.data)!="reboot:efex\x00"{t.Fatalf("bad reboot packet %+v %v",p,e)}
}
func TestRebootWithoutModelFilter(t *testing.T){
 for _,b:=range []string{"device::\x00",strings.ReplaceAll(banner,"Cubic","Other"),"device::ro.product.model=Cinemood-ONE;\x00"}{
  m:=&transcript{};send(&m.input,packet{cnxn,version,maxData,[]byte(b)});send(&m.input,packet{okay,9,1,nil})
  sent,e:=RebootEFEX(m,nil);if !sent||e!=nil||!bytes.Contains(m.output.Bytes(),[]byte("reboot:efex")){t.Fatalf("reboot failed: %v %v",sent,e)}
 }
}
func TestAuthorizationRequired(t *testing.T){
 m:=&transcript{};send(&m.input,packet{auth,1,0,bytes.Repeat([]byte{0x42},20)})
 sent,e:=RebootEFEX(m,nil);if sent||e==nil||bytes.Contains(m.output.Bytes(),[]byte("reboot:efex")){t.Fatalf("authorization bypassed: %v %v",sent,e)}
}
func TestAuthorizationAndPublicKey(t *testing.T){
 k,e:=rsa.GenerateKey(rand.Reader,2048);if e!=nil{t.Fatal(e)}
 m:=&transcript{};token:=bytes.Repeat([]byte{0x42},20)
 send(&m.input,packet{auth,1,0,token});send(&m.input,packet{auth,1,0,token});send(&m.input,packet{cnxn,version,maxData,[]byte(banner)});send(&m.input,packet{okay,7,1,nil})
 sent,e:=RebootEFEX(m,func()(*rsa.PrivateKey,error){return k,nil});if !sent||e!=nil{t.Fatalf("%v %v",sent,e)}
 receive(&m.output);sig,e:=receive(&m.output);if e!=nil||sig.cmd!=auth||sig.a0!=2||len(sig.data)!=256{t.Fatalf("bad auth signature %v",e)}
 if e=rsa.VerifyPKCS1v15(&k.PublicKey,crypto.SHA1,token,sig.data);e!=nil{t.Fatalf("invalid RSA signature %v",e)}
 pub,e:=receive(&m.output);if e!=nil||pub.cmd!=auth||pub.a0!=3{t.Fatalf("bad public key %v",e)}
 b,e:=base64.StdEncoding.DecodeString(strings.Fields(string(pub.data))[0]);if e!=nil||len(b)!=524||binary.LittleEndian.Uint32(b)!=64||binary.LittleEndian.Uint32(b[520:])!=65537{t.Fatalf("bad key encoding %v",e)}
 mod:=append([]byte(nil),b[8:264]...);for i,j:=0,len(mod)-1;i<j;i,j=i+1,j-1{mod[i],mod[j]=mod[j],mod[i]}
 if new(big.Int).SetBytes(mod).Cmp(k.N)!=0{t.Fatal("wrong modulus")}
}
func TestInvalidPacket(t *testing.T){
 m:=&transcript{};send(&m.input,packet{cnxn,version,maxData,[]byte(banner)});m.input.Bytes()[20]^=0xff
 sent,e:=RebootEFEX(m,nil);if sent||e==nil{t.Fatalf("invalid packet accepted")}
}
