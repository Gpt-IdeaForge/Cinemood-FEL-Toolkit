package fel
import("bytes";"testing")
func TestA33SIDReadOnly(t *testing.T){
 v:=Version{SoC:A33,Protocol:1,Scratchpad:0x7e00}
 sid:=[16]byte{0x2a,0x87,0x61,4,6,0x20,0x0c,0x89,0xa7,0xa9,0xb7,0xaa,0,0,0,0}
 mk:=func(a,b []byte)*mock{return &mock{input:bytes.NewReader(append(readReply(a),readReply(b)...))}}
 m:=mk(sid[:],sid[:]);got,e:=ReadSID(m,v)
 if e!=nil||got!=sid||bytes.Count(m.output.Bytes(),reqBytes(0x103,a33SIDAddress,16))!=2{t.Fatalf("SID read: %x %v",got,e)}
 if bytes.Contains(m.output.Bytes(),reqBytes(0x101,a33SIDAddress,16))||bytes.Contains(m.output.Bytes(),reqBytes(0x102,a33SIDAddress,0)){t.Fatal("SID write/execute")}
 changed:=sid;changed[0]^=1
 for _,p:=range [][2][]byte{{sid[:],changed[:]},{make([]byte,16),make([]byte,16)},{bytes.Repeat([]byte{0xff},16),bytes.Repeat([]byte{0xff},16)}}{
  m=mk(p[0],p[1]);got,e=ReadSID(m,v);if e!=nil||got!=([16]byte{}){t.Fatal("invalid SID accepted")}
 }
 m=&mock{input:bytes.NewReader(nil)};if _,e=ReadSID(m,Version{});e==nil||m.output.Len()!=0{t.Fatal("unsupported SoC accessed")}
 m=&mock{input:bytes.NewReader(nil)};if _,e=ReadSID(m,v);e==nil{t.Fatal("transport failure ignored")}
}
