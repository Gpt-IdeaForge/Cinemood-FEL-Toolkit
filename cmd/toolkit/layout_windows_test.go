package main

import (
 "fmt"
 "testing"
 "unsafe"
)

func checkLayout(t *testing.T,s layoutSpec){
 t.Helper()
 plan:=makeLayout(s)
 for name,a:=range plan{
  if a.x<0||a.y<0||a.w<=0||a.h<=0||a.x+a.w>s.width||a.y+a.h>s.height{
   t.Fatalf("%s outside client: %+v in %dx%d",name,a,s.width,s.height)
  }
  for other,b:=range plan{
   if name>=other{continue}
   if a.x<b.x+b.w&&b.x<a.x+a.w&&a.y<b.y+b.h&&b.y<a.y+a.h{
    t.Fatalf("overlap %s %+v and %s %+v",name,a,other,b)
   }
  }
 }
 if s.log{
  name:="powerlog";if s.tool==4{name="sdlog"};if s.tool==5{name="usbtestlog"};if s.tool==6{name="bulklog"};a,b:=plan["body"],plan[name]
  if b.y-a.y-a.h<units(9,s.dpi){t.Fatal("missing gap between summary and journal")}
 }
}
func TestLayoutAtMultipleDPIAndWindowSizes(t *testing.T){
 for _,dpi:=range []int{96,120,144,192,240,288}{
  for _,size:=range [][2]int{{650,470},{740,500},{650,560},{950,700}}{
   for _,mode:=range []struct{ops,adb,link,log bool}{
    {},{false,false,true,false},{false,true,false,false},{false,true,true,false},{true,false,false,false},{true,false,false,true},
   }{
    for _,long:=range []bool{false,true}{
     name:=fmt.Sprintf("%d_%dx%d_%v_%t",dpi,size[0],size[1],mode,long)
     t.Run(name,func(t *testing.T){
      h:=func(n int)int{return units(n,dpi)}
      s:=layoutSpec{width:h(size[0]),height:h(size[1]),dpi:dpi,statusHeight:h(20),detailHeight:h(32),titleHeight:h(18),bodyHeight:h(64),operations:mode.ops,adb:mode.adb,link:mode.link,log:mode.log}
      if long{s.statusHeight=h(80);s.detailHeight=h(200);s.titleHeight=h(100);s.bodyHeight=h(600)}
      checkLayout(t,s)
      if s.log&&!long&&size==[2]int{740,500}&&makeLayout(s)["powerlog"].h<h(100){t.Fatal("journal too short at default size")}
     })
    }
   }
  }
 }
}
func TestWin32FontStructSizes(t *testing.T){
 if unsafe.Sizeof(logFont{})!=92||unsafe.Sizeof(nonClientMetrics{})!=504||unsafe.Sizeof(minMaxInfo{})!=40{t.Fatal("Win32 structure size mismatch")}
}
func TestNativeDialogFontLayout(t *testing.T){
 // Measure actual translated strings with Windows GDI, not assumed character widths.
 initDialogFonts()
 defer func(){
  for _,h:=range []uintptr{font,smallFont,titleFont,statusFont,linkFont,brandFont}{if h!=0{deleteObject.Call(h)}}
  english=false
 }()
 dc,_,_:=getDC.Call(0)
 if dc==0{t.Skip("no display DC available")}
 defer releaseDC.Call(0,dc)
 for _,en:=range []bool{false,true}{
  english=en
  for _,state:=range []connectionState{"none","ready","adb","adb_server","adb_auth","adb_driver","adb_offline","adb_multiple","unknown","driver","openerror","error","scanerror","multiple","unsupported","transition"}{
   v:=viewFor(result{state:state,detail:"USB VID 1F3A PID EFE8 | Sample device / RSB status 0x00000000"})
   u:=func(n int)int{return units(n,layoutDPI)}
   w,h:=u(650),u(470)
   s:=layoutSpec{width:w,height:h,dpi:layoutDPI,statusHeight:measure(dc,statusFont,v.status,w-u(136)),detailHeight:measure(dc,font,v.detail,w-u(40)),titleHeight:measure(dc,titleFont,v.heading,w-u(40)),bodyHeight:measure(dc,font,v.body,w-u(40)),adb:v.adbAction,link:v.linkURL!=""}
   checkLayout(t,s)
   plan:=makeLayout(s)
   for _,pair:=range []struct{name string;need int}{{"status",s.statusHeight},{"instructions",s.titleHeight},{"body",s.bodyHeight},{"detail",s.detailHeight}}{
    if pair.need>plan[pair.name].h{t.Fatalf("%s en=%v: %s has %dpx for %dpx",state,en,pair.name,plan[pair.name].h,pair.need)}
   }
  }
 }
}

func TestSeparateToolScreens(t *testing.T){
 for _,dpi:=range []int{96,120,144,192,240,288}{
  for _,size:=range [][2]int{{650,470},{740,500},{650,560},{950,700}}{
   for _,tool:=range []int{2,3,4,5,6,7}{
    if (tool==5||tool==6)&&size[1]<560{continue}
    h:=func(n int)int{return units(n,dpi)}
    s:=layoutSpec{width:h(size[0]),height:h(size[1]),dpi:dpi,statusHeight:h(20),detailHeight:h(32),titleHeight:h(18),bodyHeight:h(64),operations:true,tool:tool,log:tool!=2&&tool!=7}
    checkLayout(t,s)
    plan:=makeLayout(s)
    if tool==4{if _,ok:=plan["powerlog"];ok{t.Fatal("power journal on SD screen")};if plan["sdlog"].h<h(64){t.Fatal("SD journal too short")}}
    if tool==5{if _,ok:=plan["sdlog"];ok{t.Fatal("SD journal on USB test screen")};if plan["usbtestlog"].h<h(64){t.Fatal("USB journal too short")}}
    if tool==6&&plan["bulklog"].h<h(64){t.Fatal("Bulk journal too short")}
    if tool==3{if _,ok:=plan["sdlog"];ok{t.Fatal("SD journal on power screen")}}
   }
  }
 }
}

func TestMSCEjectButtonLayout(t *testing.T){
 for _,dpi:=range []int{96,120,144,192,240,288}{
  u:=func(n int)int{return units(n,dpi)}
  for _,tool:=range []int{1,5}{
   s:=layoutSpec{width:u(650),height:u(560),dpi:dpi,statusHeight:u(24),detailHeight:u(38),titleHeight:u(22),bodyHeight:u(95),operations:tool==5,tool:tool,log:tool==5,msc:tool==1}
   checkLayout(t,s);if p:=makeLayout(s)["mscexit"];p.w<u(250){t.Fatalf("eject button too narrow: %+v",p)}
  }
 }
}

func TestMediumOptions(t *testing.T){
 for _,dpi:=range []int{96,120,144,192,240,288}{
  u:=func(n int)int{return units(n,dpi)}
  s:=layoutSpec{width:u(650),height:u(560),dpi:dpi,tool:5,operations:true,log:true,bodyHeight:u(78)}
  checkLayout(t,s);p:=makeLayout(s)
  if p["ramro"].y>=p["ramradio"].y||p["ramradio"].y>=p["sdradio"].y||p["ramfill"].y!=p["ramradio"].y||p["ramfill"].x<=p["ramsize"].x{t.Fatal("RAM options not on RAM row")}
  s.sdMedium=true;checkLayout(t,s);p=makeLayout(s)
  if p["ramro"].y>=p["sdradio"].y{t.Fatal("read-only option follows SD selector")}
  for _,n:=range []string{"ramlabel","ramsize","ramfill"}{if _,ok:=p[n];ok{t.Fatal("RAM-only control in SD layout")}}
 }
}
