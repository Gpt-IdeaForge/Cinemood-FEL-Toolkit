package fel
import ("encoding/binary";"strings";"testing")
func TestMSCTraceSessionAndWrap(t *testing.T){
 b:=make([]byte,mscTraceSize)
 put:=func(off int,v uint32){binary.LittleEndian.PutUint32(b[off:],v)}
 serial:="CFT0123456789ABCDEF"
 put(0,0x34524354);copy(b[4:],serial);put(24,70);put(28,1)
 for i:=uint32(1);i<=70;i++{
  off:=32+int((i-1)%mscTraceCount)*16
  put(off,6<<24|i);put(off+4,i);put(off+8,12);put(off+12,1)
 }
 got:=parseMSCTrace(b,serial)
 if !got.Valid||len(got.Entries)!=62||got.Entries[0].Sequence!=9||got.Entries[61].Sequence!=70||!strings.Contains(got.String(),"CSW tag=00000046 residue=12 status=1"){t.Fatalf("%+v",got)}
 if parseMSCTrace(b,"CFTFFFFFFFFFFFFFFFF").Valid{t.Fatal("wrong session accepted")}
 put(32+int((70-1)%mscTraceCount)*16,0)
 if parseMSCTrace(b,serial).Valid{t.Fatal("torn record accepted")}
}
