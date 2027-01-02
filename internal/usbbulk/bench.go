package usbbulk
import(
 "bytes"
 "encoding/binary"
 "fmt"
 "io"
 "time"
)
const (Magic uint32=0x4b4c5542; Buffer=128*1024)
type Status struct{
 State,Mode,Packet,Double,Offset,PIO,DMA,Transactions,Mismatches,Ticks,Error,Total uint32
}
func decodeStatus(b []byte)(Status,error){
 if len(b)!=52||binary.LittleEndian.Uint32(b)!=Magic{return Status{},fmt.Errorf("invalid USB Bulk status signature")}
 var v [12]uint32;for i:=range v{v[i]=binary.LittleEndian.Uint32(b[4+i*4:])}
 return Status{v[0],v[1],v[2],v[3],v[4],v[5],v[6],v[7],v[8],v[9],v[10],v[11]},nil
}
type Transport interface{
 io.Reader;io.Writer
 BulkControl(typ,request byte,value,index uint16,b []byte)error
 PacketSize()uint16
}
func ReadStatus(t Transport)(Status,error){
 b:=make([]byte,52);if e:=t.BulkControl(0xc0,0xb1,0,0,b);e!=nil{return Status{},e}
 return decodeStatus(b)
}
func word(i uint32)uint32{x:=i*0x9e3779b9+0x12345678;x^=x>>16;x*=0x85ebca6b;x^=x>>13;return x}
func pattern(n int)[]byte{
 b:=make([]byte,n);for i:=0;i<n;i+=4{binary.LittleEndian.PutUint32(b[i:],word(uint32(i%Buffer/4)))};return b
}
type Run struct{ Mode,BlockKiB,MiB int; Seconds float64; Status Status }
func(r Run) String()string{
 name:=[]string{"PIO IN","DMA IN","PIO OUT+verify","DMA OUT+verify"}[r.Mode]
 b:=float64(r.MiB)*1048576
 return fmt.Sprintf("%s | %d KiB | %d MiB | host %.3f s | %.2f MB/s (%.2f MiB/s) | PIO %d B | DMA %d B / %d | error %d | mismatches %d | native %.3f s",
 name,r.BlockKiB,r.MiB,r.Seconds,b/r.Seconds/1e6,b/r.Seconds/1048576,r.Status.PIO,r.Status.DMA,r.Status.Transactions,r.Status.Error,r.Status.Mismatches,float64(r.Status.Ticks)/24e6)
}
func writeAll(w io.Writer,b []byte)error{
 for len(b)>0{n,e:=w.Write(b);if e!=nil{return e};if n<=0||n>len(b){return io.ErrShortWrite};b=b[n:]};return nil
}
func Benchmark(t Transport,mode,blockKiB,mib int)(Run,error){
 run:=Run{Mode:mode,BlockKiB:blockKiB,MiB:mib}
 if mode<0||mode>3||mib<1||mib>128||(blockKiB!=4&&blockKiB!=64&&blockKiB!=1024){return run,fmt.Errorf("invalid test parameters")}
 s,e:=ReadStatus(t);if e!=nil{return run,e}
 if s.Error!=0||(s.State!=0&&s.State!=4)||s.Packet!=uint32(t.PacketSize())||((mode==1||mode==3)&&s.Packet!=512){return run,fmt.Errorf("device not ready: %+v",s)}
 n:=blockKiB*1024;total:=mib*1048576;expected:=pattern(max(n,Buffer));buf:=make([]byte,n)
 if mode==3{expected=make([]byte,total);for i:=0;i<total;i+=4{binary.LittleEndian.PutUint32(expected[i:],word(uint32(i/4)))}}
 if e=t.BulkControl(0x40,0xb0,uint16(mib),uint16(mode),nil);e!=nil{return run,e}
 start:=time.Now()
 for pos:=0;pos<total;pos+=n{
  off:=pos%Buffer;if n>=Buffer{off=0};if mode==3{off=pos}
  want:=expected[off:off+n]
  if mode==2||mode==3{if e=writeAll(t,want);e!=nil{return run,fmt.Errorf("OUT at %d: %w",pos,e)}}else{
   if _,e=io.ReadFull(t,buf);e!=nil{return run,fmt.Errorf("IN at %d: %w",pos,e)}
   if !bytes.Equal(buf,want){return run,fmt.Errorf("IN data mismatch at request offset %d",pos)}
  }
 }
 run.Seconds=time.Since(start).Seconds()
 // Host's transfer completion can precede the firmware drain/counter update.
 for i:=0;i<50;i++{
  s,e=ReadStatus(t);if e!=nil{return run,e}
  run.Status=s
  if s.State==4||s.Error!=0{break};time.Sleep(10*time.Millisecond)
 }
 if s.State!=4||s.Error!=0||s.Mode!=uint32(mode)||s.Offset!=uint32(total)||s.Total!=uint32(total)||s.Mismatches!=0||s.PIO+s.DMA!=uint32(total){return run,fmt.Errorf("native counter/integrity mismatch: %+v",s)}
 if ((mode==1||mode==3)&&(s.PIO!=0||s.DMA!=uint32(total)||s.Transactions!=uint32(total/Buffer)))||
 (mode!=1&&mode!=3&&(s.DMA!=0||s.Transactions!=0||s.PIO!=uint32(total))){return run,fmt.Errorf("unexpected transfer path: %+v",s)}
 return run,nil
}
