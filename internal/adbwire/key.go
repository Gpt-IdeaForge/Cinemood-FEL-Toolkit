package adbwire
import(
 "crypto/rand"
 "crypto/rsa"
 "crypto/x509"
 "encoding/pem"
 "fmt"
 "os"
 "path/filepath"
)
// LocalKey is invoked only by a user-requested ADB operation if Android
// challenges the connection. It does not import, inspect or overwrite adb.exe keys.
func LocalKey()(*rsa.PrivateKey,error){
 root,e:=os.UserConfigDir();if e!=nil{return nil,e}
 dir:=filepath.Join(root,"Cinemood-FEL-Toolkit")
 path:=filepath.Join(dir,"adbkey.pem")
 if data,e:=os.ReadFile(path);e==nil{
  block,_:=pem.Decode(data)
  if block==nil||block.Type!="RSA PRIVATE KEY"{return nil,fmt.Errorf("invalid Toolkit ADB key")}
  k,e:=x509.ParsePKCS1PrivateKey(block.Bytes)
  if e!=nil{return nil,e}
  if k.N.BitLen()!=2048||k.E!=65537{return nil,fmt.Errorf("unsupported Toolkit ADB key")}
  return k,nil
 }else if !os.IsNotExist(e){return nil,e}
 if e=os.MkdirAll(dir,0700);e!=nil{return nil,e}
 k,e:=rsa.GenerateKey(rand.Reader,2048);if e!=nil{return nil,e}
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{return nil,e}
 e=pem.Encode(f,&pem.Block{Type:"RSA PRIVATE KEY",Bytes:x509.MarshalPKCS1PrivateKey(k)})
 closeErr:=f.Close()
 if e!=nil{return nil,e};if closeErr!=nil{return nil,closeErr}
 return k,nil
}
