package power

import(
 "testing"
 "time"
)
type fake struct{
 mem map[uint32]uint32
 pmic map[byte]byte
 writes []word
 final []word
 fail bool
}
func fixture()*fake{return &fake{mem:map[uint32]uint32{0x01f01428:0x40,0x01f02c00:0xffff0000},
 pmic:map[byte]byte{3:6,0x82:0xe0,0x32:0x43,0x78:0xdb,0x79:2,0x7a:0x2e,0x7b:8,0x01:0x70,0xb9:0xa8,0xe0:0}}}
func(f *fake)Read32(a uint32)(uint32,error){return f.mem[a],nil}
func(f *fake)Write32(a,v uint32)error{
 f.writes=append(f.writes,word{a,v});f.mem[a]=v
 if a==rsb&&v==0x80{
  f.mem[status]=1
  if f.fail{f.mem[status]=2}
  if f.mem[cmd]==0x8b{f.mem[data]=uint32(f.pmic[byte(f.mem[rsb+0x10])])}
 }
 return nil
}
func(f *fake)WriteFinal32(a,v uint32)(bool,error){f.final=append(f.final,word{a,v});return true,nil}
func noWait(time.Duration){}
func TestBatteryMonitor(t *testing.T){
 f:=fixture();p,e:=initialize(f,noWait);if e!=nil{t.Fatal(e)}
 if f.mem[0x01f01428]!=0x49||f.mem[0x01f02c00]!=0xffff0022{t.Fatal("RSB initialization clobbered bits")}
 s,e:=p.ReadBattery();if e!=nil{t.Fatal(e)}
 if s.Voltage<3.85||s.Voltage>3.86||s.Charge!=744||s.Discharge!=0||!s.Charging||s.SOC!=40||!s.GaugeValid||s.CapacityConfigured{t.Fatalf("sample: %+v",s)}
 for _,w:=range f.writes{if w.a==cmd&&w.v==0x4e{t.Fatal("monitor wrote to PMIC")}}
 if len(f.final)!=0{t.Fatal("monitor dispatched a reset")}
 f.pmic[0xb9]=0xff
 s,e=p.ReadBattery();if e!=nil||s.GaugeValid{t.Fatal("invalid SOC accepted")}
 f.pmic[0x82]=0
 if _,e=p.ReadBattery();e==nil{t.Fatal("disabled ADC accepted")}
}
func TestPowerOffOnlyShutdownBit(t *testing.T){
 f:=fixture();p,e:=initialize(f,noWait);if e!=nil{t.Fatal(e)}
 sent,e:=p.PowerOff();if !sent||e!=nil{t.Fatalf("%v %v",sent,e)}
 if len(f.final)!=1||f.final[0]!=(word{rsb,0x80})||f.mem[cmd]!=0x4e||f.mem[rsb+0x10]!=0x32||f.mem[data]!=0xc3{t.Fatal("wrong shutdown sequence")}
}
func TestWrongPMICAndRSBError(t *testing.T){
 for _,bad:=range []bool{false,true}{
  f:=fixture();f.pmic[3]=5;f.fail=bad
  if _,e:=initialize(f,noWait);e==nil{t.Fatal("wrong PMIC or RSB error accepted")}
  if len(f.final)!=0{t.Fatal("unexpected final write")}
  for _,w:=range f.writes{if w.a==cmd&&w.v==0x4e{t.Fatal("unexpected PMIC data write")}}
 }
}
func TestWatchdog(t *testing.T){
 f:=fixture();sent,e:=RebootA33(f)
 if !sent||e!=nil||len(f.final)!=1||f.final[0]!=(word{0x01c20cb8,1})||len(f.writes)!=0{t.Fatal("wrong watchdog sequence")}
}
