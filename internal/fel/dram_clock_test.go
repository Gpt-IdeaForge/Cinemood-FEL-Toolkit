package fel

import (
 "fmt"
 "reflect"
 "strings"
 "testing"
 "time"
)

type clockWrite struct{a,v uint32}
type clockModel struct{
 regs map[uint32]uint32
 writes []clockWrite
 lockAfter,pllReads int
 failWrite, badWrite uint32
 failWriteIndex int
 failRead, failReadAfterWrite uint32
 disturb uint32
 controllerReads int
}
func directClockModel()*clockModel{
 // Independent literal snapshot from the actual no-card FEL capture.
 return &clockModel{lockAfter:3,regs:map[uint32]uint32{
  0x01c20000:0x90001300,0x01c20020:0x00001000,0x01c20028:0x00041811,
  0x01c2004c:0x00001800,0x01c20050:0x00020003,0x01c20054:0x00002110,
  0x01c20060:0x01000000,0x01c202c0:0x01000000,0x01c200f4:1,
  0x01c200f8:0x30,0x01c200fc:0x80000000,0x01c2015c:0,
 }}
}
func(m *clockModel)Read32(a uint32)(uint32,error){
 if a==m.failRead||(a==m.failReadAfterWrite&&len(m.writes)>0){return 0,fmt.Errorf("transport read failed")}
 if a>=0x01c62000&&a<0x01c64000{
  m.controllerReads++
  if m.regs[0x01c20060]&0x4000==0||m.regs[0x01c202c0]&0x4000==0{return 0,fmt.Errorf("controller read with gates off")}
 }
 if a==0x01c20028&&m.regs[a]==0x80041811{
  m.pllReads++
  if m.lockAfter>0&&m.pllReads>=m.lockAfter{m.regs[a]|=0x10000000}
 }
 v,ok:=m.regs[a];if !ok{return 0,fmt.Errorf("unexpected register %08X",a)};return v,nil
}
func(m *clockModel)Write32(a,v uint32)error{
 m.writes=append(m.writes,clockWrite{a,v})
 if a==m.failWrite||(m.failWriteIndex>0&&len(m.writes)==m.failWriteIndex){return fmt.Errorf("transport write failed")}
 if a==m.badWrite{return nil}
 m.regs[a]=v
 if a==0x01c2015c&&v==0x81000002&&m.disturb!=0{m.regs[m.disturb]^=1}
 return nil
}
func clockNoWait(time.Duration){}
var directClockWrites=[]clockWrite{
 {0x01c20028,0x80041811},{0x01c20020,3},
 {0x01c20060,0x01000040},{0x01c202c0,0x01000040},
 {0x01c2015c,0x01000002},{0x01c2015c,0x81000002},
}
func TestDirectFELClockNormalization(t *testing.T){
 m:=directClockModel()
 mode,cold,e:=prepareDRAMClocks(m,clockNoWait)
 if e!=nil||!cold||!strings.Contains(mode,"direct BootROM")||!strings.Contains(mode,"locked"){t.Fatalf("%q %v %v",mode,cold,e)}
 if !reflect.DeepEqual(m.writes,directClockWrites)||m.pllReads!=3||m.controllerReads!=0{t.Fatalf("writes %#v, pll polls %d, controller reads %d",m.writes,m.pllReads,m.controllerReads)}
 if !matchesSnapshot(m.regs,cpuProfile)||!matchesSnapshot(m.regs,coldDRAM){t.Fatal("wrong final snapshot")}
 // Once normalized, a second preflight must not write clock registers.
 m.writes=nil
 mode,cold,e=prepareDRAMClocks(m,clockNoWait)
 if e!=nil||!cold||!strings.Contains(mode,"established cold")||len(m.writes)!=0{t.Fatalf("existing profile changed: %q %v %v %#v",mode,cold,e,m.writes)}
}
func TestEstablishedFELWarmUnchanged(t *testing.T){
 m:=directClockModel()
 for _,r:=range append(append([]dramReg{},cpuProfile...),coldDRAM...){m.regs[r.addr]=r.value}
 for _,r:=range warmDRAM{m.regs[r.addr]=m.regs[r.addr]&^r.mask|r.value}
 mode,cold,e:=prepareDRAMClocks(m,clockNoWait)
 if e!=nil||cold||!strings.Contains(mode,"established warm")||len(m.writes)!=0||m.controllerReads!=4{t.Fatalf("%q %v %v, writes %#v, controller reads %d",mode,cold,e,m.writes,m.controllerReads)}
}
func TestDirectFELRejectsUnknownSnapshots(t *testing.T){
 for _,r:=range directFEL{
  t.Run(fmt.Sprintf("%08X",r.addr),func(t *testing.T){
   m:=directClockModel();m.regs[r.addr]^=1
   _,cold,e:=prepareDRAMClocks(m,clockNoWait)
   if e==nil||cold||len(m.writes)!=0||m.controllerReads!=0||!strings.Contains(e.Error(),fmt.Sprintf("%08X",r.addr)){t.Fatalf("unknown snapshot not rejected: %v %v %#v",cold,e,m.writes)}
  })
 }
}
func TestDirectFELPLLLockFailure(t *testing.T){
 m:=directClockModel();m.lockAfter=0
 _,cold,e:=prepareDRAMClocks(m,clockNoWait)
 if e==nil||cold||!strings.Contains(e.Error(),"lock timeout")||!reflect.DeepEqual(m.writes,directClockWrites[:1])||m.pllReads!=20||m.controllerReads!=0{t.Fatalf("lock failure: %v %v %#v",cold,e,m.writes)}
}
func TestDirectFELStopsOnClockFailure(t *testing.T){
 for i,w:=range directClockWrites[:len(directClockWrites)-1]{
  for _,kind:=range []string{"write","readback","read"}{
   t.Run(fmt.Sprintf("%s-%08X",kind,w.a),func(t *testing.T){
    m:=directClockModel()
    switch kind{case "write":m.failWrite=w.a;case "readback":m.badWrite=w.a;case "read":m.failReadAfterWrite=w.a}
    _,cold,e:=prepareDRAMClocks(m,clockNoWait)
    if e==nil||cold||!reflect.DeepEqual(m.writes,directClockWrites[:i+1])||m.controllerReads!=0{t.Fatalf("did not stop: %v %v %#v",cold,e,m.writes)}
   })
  }
 }
 m:=directClockModel();m.failWriteIndex=len(directClockWrites)
 if _,cold,e:=prepareDRAMClocks(m,clockNoWait);e==nil||cold||!reflect.DeepEqual(m.writes,directClockWrites){t.Fatal("accepted failed MBUS enable")}
 m=directClockModel();m.failRead=0x01c200fc
 if _,_,e:=prepareDRAMClocks(m,clockNoWait);e==nil||len(m.writes)!=0{t.Fatal("wrote after incomplete preflight")}
}
func TestDirectFELRechecksWholeProfile(t *testing.T){
 m:=directClockModel();m.disturb=0x01c20054
 _,cold,e:=prepareDRAMClocks(m,clockNoWait)
 if e==nil||cold||!strings.Contains(e.Error(),"post-init CCU mismatch")||!reflect.DeepEqual(m.writes,directClockWrites){t.Fatalf("%v %v %#v",cold,e,m.writes)}
}
