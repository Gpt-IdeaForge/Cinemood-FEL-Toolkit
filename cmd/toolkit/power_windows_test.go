package main

import(
 "context"
 "strings"
 "testing"
 "time"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/power"
)

func TestPowerMonitorText(t *testing.T){
 defer func(){english=false;powerKind="";powerStopping=false;clearPowerHistory()}()
 powerKind="monitor"
 latestSample=&power.Sample{At:time.Date(2026,1,1,12,30,0,0,time.UTC),Voltage:3.847,Charge:743,SOC:41,Charging:true,GaugeValid:true}
 powerHistory=[]power.Sample{*latestSample}
 english=false
 if !strings.Contains(powerBody(),"3,847 В")||!strings.Contains(powerBody(),"41%")||!strings.Contains(formatPowerLog(),"12:30:00"){t.Fatal("missing Russian sample information")}
 english=true
 if !strings.Contains(powerBody(),"3.847 V")||!strings.Contains(powerBody(),"41%")||!strings.Contains(formatPowerLog(),"743 mA"){t.Fatal("missing English sample information")}
 latestSample.GaugeValid=false
 if strings.Contains(powerBody(),"41%"){t.Fatal("invalid SOC displayed as valid")}
}

func TestMonitorFirstSampleAndCancellation(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second)
 defer cancel()
 reads,published:=0,0
 e:=monitorSamples(ctx,time.Hour,func()(power.Sample,error){reads++;return power.Sample{SOC:30},nil},func(s power.Sample)bool{
  published++;if s.SOC!=30{t.Fatal("wrong sample")};cancel();return true
 })
 if e!=nil||reads!=1||published!=1{t.Fatalf("first sample delayed or repeated: %d %d %v",reads,published,e)}
}
