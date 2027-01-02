package usbtest
import "testing"
func TestStableIdentityAndIndependentSession(t *testing.T){
 sid:=[16]byte{0x2a,0x87,0x61,0x04,0x06,0x20,0x0c,0x89,0xa7,0xa9,0xb7,0xaa,0,0,0,0}
 other:=sid;other[7]^=1
 seen:=map[string]bool{}
 for _,mode:=range []Mode{RAM,SD,Bulk}{
  a,e:=NewIdentity(sid,mode);if e!=nil||!a.Valid()||!a.Stable{t.Fatalf("identity: %v",e)}
  b,e:=NewIdentity(sid,mode);if e!=nil||a.Serial!=b.Serial||a.Cookie==b.Cookie{t.Fatal("serial/session separation")}
  if seen[a.Serial]{t.Fatal("mode collision")};seen[a.Serial]=true
  c,e:=NewIdentity(other,mode);if e!=nil||a.Serial==c.Serial{t.Fatal("different board matched")}
 }
 a,e:=NewIdentity([16]byte{},RAM);if e!=nil||a.Stable||!a.Valid(){t.Fatal("random fallback")}
 b,e:=NewIdentity([16]byte{},RAM);if e!=nil||a.Serial==b.Serial{t.Fatal("fallback reused serial")}
 if _,e=NewIdentity(sid,"bad");e==nil{t.Fatal("invalid mode")}
}
