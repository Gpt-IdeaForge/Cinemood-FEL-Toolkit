package main

import(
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
