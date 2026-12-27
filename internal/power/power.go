// Package power implements the CINEMOOD A33/AXP22x FEL power scripts.
// No charger, capacity, protection, voltage or storage settings are changed.
package power

import (
 "fmt"
 "time"
)

type Registers interface{
 Read32(uint32)(uint32,error)
 Write32(uint32,uint32)error
 WriteFinal32(uint32,uint32)(bool,error)
}

const (
 rsb=0x01f03400
 status=rsb+0x0c
 data=rsb+0x1c
 addr=rsb+0x30
 cmd=rsb+0x2c
)

// Controller owns an initialized single RSB bus on a verified A33 session.
type Controller struct{
 regs Registers
 wait func(time.Duration)
}

func Open(r Registers)(*Controller,error){return initialize(r,time.Sleep)}
func initialize(r Registers,wait func(time.Duration))(*Controller,error){
 p:=&Controller{regs:r,wait:wait}
 for _,f:=range []struct{a,m,v uint32}{
  {0x01f01428,0x09,0x09},{0x01f014b0,0x09,0x09},
  {0x01f02c00,0xff,0x22},{0x01f02c14,0x0f,0x0a},{0x01f02c1c,0x0f,0x05},
 }{
  old,e:=r.Read32(f.a);if e!=nil{return nil,e}
  if e=r.Write32(f.a,(old &^ f.m)|f.v);e!=nil{return nil,e}
 }
 if e:=r.Write32(rsb,1);e!=nil{return nil,e}
 wait(100*time.Millisecond)
 if e:=p.write([]word{{rsb+4,0x050b},{status,7},{rsb+0x28,0x807c3e00}});e!=nil{return nil,e}
 wait(300*time.Millisecond)
 if _,e:=r.Read32(status);e!=nil{return nil,e}
 if e:=p.write([]word{{status,7},{addr,0x002d03a3},{cmd,0xe8},{rsb,0x80}});e!=nil{return nil,e}
 wait(100*time.Millisecond)
 if _,e:=r.Read32(status);e!=nil{return nil,e}
 // An already-assigned runtime address is allowed, but actual communication
 // with the expected PMIC must work before proceeding.
 id,e:=p.read(3);if e!=nil{return nil,e}
 if id!=6{return nil,fmt.Errorf("unexpected PMIC ID 0x%02x (expected 0x06)",id)}
 return p,nil
}
type word struct{a,v uint32}
func(p *Controller) write(ws []word)error{
 for _,w:=range ws{if e:=p.regs.Write32(w.a,w.v);e!=nil{return fmt.Errorf("RSB register 0x%08x: %w",w.a,e)}}
 return nil
}
func(p *Controller) read(reg byte)(byte,error){
 if e:=p.write([]word{{status,7},{addr,0x002d0000},{rsb+0x10,uint32(reg)},{cmd,0x8b},{rsb,0x80}});e!=nil{return 0,e}
 p.wait(100*time.Millisecond)
 s,e:=p.regs.Read32(status);if e!=nil{return 0,e}
 if s&0x10007!=1{return 0,fmt.Errorf("PMIC register 0x%02x: RSB status 0x%08x",reg,s)}
 v,e:=p.regs.Read32(data);return byte(v),e
}

// Sample uses the exact ADC and fuel-gauge decoding from Cinemood-Monitor.ps1.
type Sample struct{
 At time.Time
 Voltage float64
 Charge,Discharge int
 Charging bool
 SOC int
 GaugeValid,CapacityConfigured bool
}
func word12(h,l byte)int{return int(h)*16+int(l&15)}
func decode(v [9]byte)Sample{
 soc:=int(v[7]&0x7f)
 return Sample{Voltage:float64(word12(v[0],v[1]))*0.0011,Charge:word12(v[2],v[3]),Discharge:word12(v[4],v[5]),
  Charging:v[6]&0x40!=0,SOC:soc,GaugeValid:v[7]&0x80!=0&&soc<=100,CapacityConfigured:v[8]&0x80!=0}
}
func(p *Controller) ReadBattery()(Sample,error){
 adc,e:=p.read(0x82);if e!=nil{return Sample{},e}
 if adc&0xc0!=0xc0{return Sample{},fmt.Errorf("battery voltage/current ADC disabled (0x82=0x%02x); PMIC settings unchanged",adc)}
 var v [9]byte
 for i,r:=range []byte{0x78,0x79,0x7a,0x7b,0x7c,0x7d,0x01,0xb9,0xe0}{
  v[i],e=p.read(r);if e!=nil{return Sample{},e}
 }
 s:=decode(v);s.At=time.Now()
 return s,nil
}
// PowerOff sets only bit 7 of the documented PMIC power-off register, just as
// Cinemood-PowerOff.ps1. The final controller write may end the USB session.
func(p *Controller) PowerOff()(bool,error){
 id,e:=p.read(3);if e!=nil{return false,e}
 if id!=6{return false,fmt.Errorf("unexpected PMIC ID 0x%02x",id)}
 old,e:=p.read(0x32);if e!=nil{return false,e}
 if old&0x80!=0{return false,fmt.Errorf("PMIC shutdown bit is already set; no repeat write")}
 if e=p.write([]word{{status,7},{addr,0x002d0000},{rsb+0x10,0x32},{data,uint32(old|0x80)},{cmd,0x4e}});e!=nil{return false,e}
 return p.regs.WriteFinal32(rsb,0x80)
}
// RebootA33 is equivalent to sunxi-fel wdreset for A33: watchdog mode = 1.
// This is a SoC reset, not a PMIC power cycle.
func RebootA33(r Registers)(bool,error){return r.WriteFinal32(0x01c20cb8,1)}

// CheckSDRail verifies the exact configuration observed on CINEMOOD IVI.
// It never changes PMIC voltage, enable bits or charging settings.
func(p *Controller) CheckSDRail()error{
 enable,e:=p.read(0x10);if e!=nil{return e}
 v,e:=p.read(0x21);if e!=nil{return e}
 if enable&2==0||v&0x1f!=0x0e{return fmt.Errorf("DCDC1 configuration differs from expected 3.0 V (0x10=%02X, 0x21=%02X); PMIC unchanged",enable,v)}
 return nil
}

// CheckDRAMRail checks the measured CINEMOOD IVI DDR3L configuration and
// actual VBUS-present status. No PMIC data registers are modified.
func(p *Controller) CheckDRAMRail()error{
 enable,e:=p.read(0x10);if e!=nil{return e}
 v,e:=p.read(0x25);if e!=nil{return e}
 if enable&0x20==0||v&0x1f!=7{return fmt.Errorf("DCDC5 profile differs from 1.35 V (0x10=%02X, 0x25=%02X); PMIC unchanged",enable,v)}
 input,e:=p.read(0);if e!=nil{return e}
 if input&0x20==0{return fmt.Errorf("PMIC VBUS not present (0x00=%02X); cannot arm cable removal detection",input)}
 return nil
}
