package fel

import (
 "bytes"
 "encoding/hex"
 "testing"
)
type mock struct {input *bytes.Reader; output bytes.Buffer}
func (m *mock) Read(b []byte)(int,error){return m.input.Read(b)}
func (m *mock) Write(b []byte)(int,error){return m.output.Write(b)}
func unhex(s string)[]byte{b,e:=hex.DecodeString(s);if e!=nil{panic(e)};return b}
func response()[]byte{
 a:=unhex("41575553000000000000000000")
 v:=unhex("4157555342464558006716000100000001004408007e00000000000000000000")
 return bytes.Join([][]byte{a,v,a,unhex("ffff000000000000"),a},nil)
}
func TestVersion(t *testing.T){
 m:=&mock{input:bytes.NewReader(response())}
 v,e:=QueryVersion(m)
 if e!=nil||v.SoC!=A33||v.Protocol!=1||v.Scratchpad!=0x7e00||!v.Supported(){t.Fatalf("%+v %v",v,e)}
 expected:=unhex("4157554300000000100000000000000c12001000000000000000000000000000"+
 "01000000000000000000000000000000"+
 "4157554300000000200000000000000c11002000000000000000000000000000"+
 "4157554300000000080000000000000c11000800000000000000000000000000")
 if !bytes.Equal(m.output.Bytes(),expected){t.Fatalf("transmitted %x",m.output.Bytes())}
}
func TestRejectedResponses(t *testing.T){
 for _,offset:=range []int{0,13,45,58,66}{
  b:=response(); b[offset]^=0xff
  if _,e:=QueryVersion(&mock{input:bytes.NewReader(b)});e==nil{t.Errorf("accepted corrupt offset %d",offset)}
 }
 for n:=0;n<len(response());n++ {
  if _,e:=QueryVersion(&mock{input:bytes.NewReader(response()[:n])});e==nil{t.Errorf("accepted truncated length %d",n)}
 }
}
func TestUnsupported(t *testing.T){
 b:=response(); b[13+9]=0x99
 v,e:=QueryVersion(&mock{input:bytes.NewReader(b)})
 if e!=nil||v.Supported(){t.Fatalf("%+v %v",v,e)}
}
func TestUnknownProtocol(t *testing.T){
 b:=response(); b[13+16]=2
 v,e:=QueryVersion(&mock{input:bytes.NewReader(b)})
 if e!=nil||v.Supported(){t.Fatalf("%+v %v",v,e)}
}
