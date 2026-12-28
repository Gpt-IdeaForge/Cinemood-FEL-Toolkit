package usbbulk
import("encoding/binary";"testing")
func TestPattern(t *testing.T){
 if word(0)!=0x0780bfc0||word(1)!=0xab8315ac||word(32767)!=0x7a091af4{t.Fatal("C/Go sequence mismatch")}
 b:=pattern(2*Buffer);if binary.LittleEndian.Uint32(b[Buffer:])!=word(0){t.Fatal("pattern wrap")}
}
func TestStatus(t *testing.T){
 b:=make([]byte,52);binary.LittleEndian.PutUint32(b,Magic)
 for i:=1;i<13;i++{binary.LittleEndian.PutUint32(b[4*i:],uint32(i))}
 s,e:=decodeStatus(b);if e!=nil||s.State!=1||s.Packet!=3||s.DMA!=7||s.Total!=12{t.Fatalf("%+v %v",s,e)}
 b[0]=0;if _,e=decodeStatus(b);e==nil{t.Fatal("bad magic accepted")}
}

type mockTransport struct{mode int;total,offset int;corrupt bool;outMismatch uint32}
func(m *mockTransport)PacketSize()uint16{return 512}
func(m *mockTransport)BulkControl(typ,req byte,v,i uint16,b []byte)error{
 if req==0xb0{m.mode=int(i);m.total=int(v)*1048576;m.offset=0;return nil}
 if req==0xb1{
  var vals [13]uint32;vals[0]=Magic;vals[2]=uint32(m.mode);vals[3]=512;vals[5]=uint32(m.offset);vals[12]=uint32(m.total);vals[9]=m.outMismatch
  if m.total!=0{vals[1]=1;if m.offset==m.total{vals[1]=4}}
  if m.mode==1||m.mode==3{vals[7]=uint32(m.offset);vals[8]=uint32(m.offset/Buffer)}else{vals[6]=uint32(m.offset)}
  for j,x:=range vals{binary.LittleEndian.PutUint32(b[j*4:],x)}
 }
 return nil
}
func(m *mockTransport)Read(b []byte)(int,error){
 for j:=0;j<len(b);j+=4{binary.LittleEndian.PutUint32(b[j:],word(uint32((m.offset+j)%Buffer/4)))}
 if m.corrupt{b[0]^=1}
 m.offset+=len(b);return len(b),nil
}
func(m *mockTransport)Write(b []byte)(int,error){
 for j:=0;j<len(b);j+=4{idx:=(m.offset+j)%Buffer/4;if m.mode==3{idx=(m.offset+j)/4};if binary.LittleEndian.Uint32(b[j:])!=word(uint32(idx)){m.outMismatch++}}
 if m.corrupt{m.outMismatch++};m.offset+=len(b);return len(b),nil
}
func TestBenchmarkCounters(t *testing.T){
 for mode:=0;mode<4;mode++{
  for _,k:=range []int{4,64,1024}{
   r,e:=Benchmark(&mockTransport{},mode,k,1)
   if e!=nil||r.Status.Offset!=1048576{t.Fatalf("mode %d size %d: %+v %v",mode,k,r,e)}
  }
 }
 if _,e:=Benchmark(&mockTransport{corrupt:true},0,4,1);e==nil{t.Fatal("corrupt payload accepted")}
 if _,e:=Benchmark(&mockTransport{corrupt:true},3,64,1);e==nil{t.Fatal("DMA OUT mismatch accepted")}
}
