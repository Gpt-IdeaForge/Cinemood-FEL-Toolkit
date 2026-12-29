package sd

import (
 "encoding/base64"
 "encoding/binary"
 _ "embed"
 "fmt"
 "strings"
 "time"
)

//go:embed idma.b64
var idmaCode string

type handoffBus interface {RunSDHandoff([]byte,uint32,uint32)([]byte,error)}
type idmaBus interface {RunSDIDMA([]byte,uint32,uint32)([]byte,error)}
type PhaseTrial struct{Clock,Status,RINT,IDST,R1,Descriptor uint32}
type IDMAResult struct{
 Status,Stage,LastCmd,RINT,IDST,R1,Descriptor,Clock,Width,PLL,HS,Mask,Phase,Bytes,Ticks1,Ticks2,CRC,CRC0,CRC16,CRC2048,RefCRC,Cleanup,Tries uint32
 Check,Switch [64]byte
 Trials [8]PhaseTrial
 Done1,Done2,FailLBA,Recovery,RecClock,RecCmd,RecIRQ,RecR1,RecStatus,Handoff uint32
 Verified bool
}
func (r IDMAResult) Rate(ticks uint32)float64{if r.Bytes==0||ticks==0{return 0};return float64(r.Bytes)*24/float64(ticks)}
func parseIDMA(data []byte)(IDMAResult,error){return parseIDMAMode(data,false)}
func parseIDMAMode(data []byte,handoff bool)(r IDMAResult,err error){
 if len(data)!=0x200||binary.LittleEndian.Uint32(data)!=0x36414453{return r,fmt.Errorf("invalid native IDMA result")}
 w:=func(i int)uint32{return binary.LittleEndian.Uint32(data[i*4:])}
 fields:=[]*uint32{&r.Status,&r.Stage,&r.LastCmd,&r.RINT,&r.IDST,&r.R1,&r.Descriptor,&r.Clock,&r.Width,&r.PLL,&r.HS,&r.Mask,&r.Phase,&r.Bytes,&r.Ticks1,&r.Ticks2,&r.CRC,&r.CRC0,&r.CRC16,&r.CRC2048,&r.RefCRC,&r.Cleanup,&r.Tries}
 for i,p:=range fields{*p=w(i+1)}
 copy(r.Check[:],data[96:160]);copy(r.Switch[:],data[160:224])
 count:=uint32(0);mask:=uint32(0)
 for i:=range r.Trials{
  off:=56+6*i;t:=PhaseTrial{w(off),w(off+1),w(off+2),w(off+3),w(off+4),w(off+5)};r.Trials[i]=t
  if t.Clock==0{continue};count++
  if i!=3||t.Clock!=0x8130030b||(t.Status!=0&&(t.Status<21||t.Status>32)){return r,fmt.Errorf("invalid phase result %d",i)}
  if t.Status==0{if t.RINT&0x4000==0||t.RINT&0xbfc2!=0||t.IDST&2==0||t.IDST&0x634!=0||t.Descriptor!=0{return r,fmt.Errorf("unconfirmed successful phase %d",i)};mask|=1<<i}
 }
 extra:=[]*uint32{&r.Done1,&r.Done2,&r.FailLBA,&r.Recovery,&r.RecClock,&r.RecCmd,&r.RecIRQ,&r.RecR1,&r.RecStatus,&r.Handoff}
 for i,p:=range extra{*p=w(104+i)}
 const passBytes=16*1024*1024
 const chunkBytes=1024*1024
 if r.Handoff!=0{
  if !handoff||r.Handoff!=1||r.Stage!=6||r.Status!=0||r.Cleanup!=1||r.Recovery!=0||r.LastCmd!=18||r.RINT&0x4000==0||r.RINT&0xbfc2!=0||r.IDST&2==0||r.IDST&0x634!=0||r.Descriptor!=0||r.R1&0xfdffe008!=0||r.Bytes!=0||r.Done1!=0||r.Done2!=0||r.Ticks1!=0||r.Ticks2!=0||r.Width!=1||r.PLL!=0x90041811||r.HS!=1||r.Tries!=1||count!=1||r.Phase!=3||r.Mask!=8||mask!=8||r.Clock!=0x8130030b||r.RefCRC!=r.CRC0||r.Check[13]&2==0||r.Switch[16]&15!=1{return r,fmt.Errorf("unconfirmed SD handoff")}
  return r,nil
 }
 if handoff&&r.Status==0{return r,fmt.Errorf("missing SD handoff marker")}
 if r.Done1>passBytes||r.Done2>passBytes||r.Done1%chunkBytes!=0||r.Done2%chunkBytes!=0||r.Done2!=0&&r.Done1!=passBytes||r.FailLBA>=passBytes/512||r.FailLBA%(chunkBytes/512)!=0||r.Recovery>6||r.Cleanup==1&&(r.Recovery!=6||r.RecClock!=0x80000000||r.RecCmd!=13||r.RecIRQ&4==0||r.RecIRQ&0xbfc2!=0||r.RecR1&0x1f00!=0x900||r.RecR1&0xfdffe008!=0||r.RecStatus&0x200!=0)||r.Cleanup==0&&r.Recovery==6{return r,fmt.Errorf("inconsistent read progress or cleanup result")}
 if r.Stage<1||r.Stage>9||r.HS>1||r.Cleanup>1||r.Tries!=count||r.Mask!=mask||r.Status!=0&&(r.Status<21||r.Status>32){return r,fmt.Errorf("inconsistent native IDMA result")}
 if r.Status==0{
  if r.Stage!=9||r.LastCmd!=18||r.RINT&0x4000==0||r.RINT&0xbfc2!=0||r.IDST&2==0||r.IDST&0x634!=0||r.Descriptor!=0||r.Cleanup!=1||r.Bytes!=16*1024*1024||r.Width!=1||r.PLL!=0x90041811||r.HS!=1||r.Tries!=1||r.Phase!=3||r.Mask!=8||r.Clock!=0x8130030b||r.Done1!=passBytes||r.Done2!=passBytes||r.FailLBA!=0||r.RefCRC!=r.CRC0||r.Check[13]&2==0||r.Switch[16]&15!=1{return r,fmt.Errorf("unconfirmed IDMA result")}
  for _,ticks:=range []uint32{r.Ticks1,r.Ticks2}{if e:=checkSpeedTiming(50000000,4,r.Bytes,time.Duration(ticks)*time.Second/24000000);e!=nil{return r,e}}
 }else if r.Bytes!=0{return r,fmt.Errorf("failed IDMA result reports verified bytes")}
 return r,nil
}
func runIDMA(r *Result,b idmaBus)error{
 if r.Capacity/512<32768||r.Capacity/512>1<<32{return fmt.Errorf("unsupported IDMA capacity")}
 code,e:=base64.StdEncoding.DecodeString(strings.TrimSpace(idmaCode));if e!=nil||len(code)<32{return fmt.Errorf("IDMA helper not built")}
 raw,execErr:=b.RunSDIDMA(code,r.RCA&0xffff0000,uint32(r.Capacity/512-1))
 if len(raw)==0{if execErr!=nil{return execErr};return fmt.Errorf("missing IDMA result")}
 x,e:=parseIDMA(raw);r.IDMA=&x
 if e!=nil{return e};if execErr!=nil{return execErr}
 if x.Status!=0{return nil}
 for _,s:=range r.Sectors{
  want:=map[uint32]uint32{0:x.CRC0,16:x.CRC16,2048:x.CRC2048}[s.LBA]
  if s.CRC32!=want{r.SpeedMismatch=true;return nil}
 }
 r.IDMA.Verified=len(r.Sectors)==3
 return nil
}

func runHandoff(r *Result,b handoffBus)error{
 // A 32-bit block count is used by SCSI BOT. Do not truncate 2 TiB media.
 if r.Capacity%512!=0||r.Capacity/512<32768||r.Capacity/512>=1<<32{return fmt.Errorf("unsupported SD MSC block count")}
 code,e:=base64.StdEncoding.DecodeString(strings.TrimSpace(idmaCode));if e!=nil||len(code)<32{return fmt.Errorf("IDMA helper not built")}
 raw,execErr:=b.RunSDHandoff(code,r.RCA&0xffff0000,uint32(r.Capacity/512-1))
 if len(raw)==0{if execErr!=nil{return execErr};return fmt.Errorf("missing SD handoff result")}
 x,e:=parseIDMAMode(raw,true);r.IDMA=&x
 if e!=nil{return e};if execErr!=nil{return execErr}
 if x.Status!=0||x.Handoff!=1{return fmt.Errorf("SD handoff failed: stage %d status %d CMD%d RINT %08X IDST %08X cleanup %d",x.Stage,x.Status,x.LastCmd,x.RINT,x.IDST,x.Cleanup)}
 if len(r.Sectors)!=3||r.Sectors[0].LBA!=0||r.Sectors[0].CRC32!=x.CRC0||r.Sectors[1].LBA!=16||r.Sectors[1].CRC32!=x.CRC16{return fmt.Errorf("SD handoff reference CRC32 mismatch")}
 r.IDMA.Verified=true
 return nil
}
