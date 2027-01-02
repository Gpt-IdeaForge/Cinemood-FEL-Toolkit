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
 if k,e:=readKey(path);e==nil{return k,nil}else if !os.IsNotExist(e){return nil,e}
 if e=os.MkdirAll(dir,0700);e!=nil{return nil,e}
 k,e:=rsa.GenerateKey(rand.Reader,2048);if e!=nil{return nil,e}
 // Write and synchronize a complete temporary key before installing it.
 // A hard link is atomic and never replaces an existing identity. If another
 // process won the race, use its complete key instead.
 f,e:=os.CreateTemp(dir,"adbkey-*.tmp");if e!=nil{return nil,e}
 defer os.Remove(f.Name())
 e=pem.Encode(f,&pem.Block{Type:"RSA PRIVATE KEY",Bytes:x509.MarshalPKCS1PrivateKey(k)})
 if e==nil{e=f.Sync()}
 closeErr:=f.Close()
 if e!=nil{return nil,e};if closeErr!=nil{return nil,closeErr}
 if e=os.Link(f.Name(),path);e!=nil{
  if os.IsExist(e){return readKey(path)}
  return nil,fmt.Errorf("could not install Toolkit ADB key without overwriting: %w",e)
 }
 return k,nil
}
func readKey(path string)(*rsa.PrivateKey,error){
 data,e:=os.ReadFile(path);if e!=nil{return nil,e}
 block,_:=pem.Decode(data)
 if block==nil||block.Type!="RSA PRIVATE KEY"{return nil,fmt.Errorf("invalid Toolkit ADB key")}
 k,e:=x509.ParsePKCS1PrivateKey(block.Bytes);if e!=nil{return nil,e}
 if k.N.BitLen()!=2048||k.E!=65537{return nil,fmt.Errorf("unsupported Toolkit ADB key")}
 return k,nil
}
