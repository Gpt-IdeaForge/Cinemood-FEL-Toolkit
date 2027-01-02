package main

import (
 "syscall"
 "unsafe"
)

// Win32's current message font is the appropriate default for native dialogs.
// All regular text, links, button labels and the journal use this size.
type logFont struct {
 height,width,escapement,orientation,weight int32
 italic,underline,strikeOut,charSet,outPrecision,clipPrecision,quality,pitchAndFamily byte
 faceName [32]uint16
}
type nonClientMetrics struct {
 size uint32
 borderWidth,scrollWidth,scrollHeight,captionWidth,captionHeight int32
 captionFont logFont
 smallCaptionWidth,smallCaptionHeight int32
 smallCaptionFont logFont
 menuWidth,menuHeight int32
 menuFont,statusFont,messageFont logFont
 paddedBorderWidth int32
}
type point struct{ X,Y int32 }
type minMaxInfo struct{ Reserved,MaxSize,MaxPosition,MinTrackSize,MaxTrackSize point }

var (
 systemParameters=user.NewProc("SystemParametersInfoW")
 createFontIndirect=gdi.NewProc("CreateFontIndirectW")
 layoutDPI=96
 uiReady bool
 renderedView connectionView
 renderedLog bool
 placed=map[string]uiRect{}
 overflowText=map[string]string{}
)
const windowStyle=0x00cf0000 // WS_OVERLAPPEDWINDOW: resize, minimize, maximize

func initDialogFonts(){
 var m nonClientMetrics
 m.size=uint32(unsafe.Sizeof(m))
 ok,_,_:=systemParameters.Call(0x29,uintptr(m.size),uintptr(unsafe.Pointer(&m)),0)
 base:=m.messageFont
 if ok==0||base.height==0{
  base=logFont{height:-int32(px(12)),weight:400,charSet:1,quality:5}
  copy(base.faceName[:],syscall.StringToUTF16("Segoe UI"))
 }
 newFont:=func(lf logFont,extra int,bold,under bool)uintptr{
  if lf.height<0{lf.height-=int32(px(extra))}else{lf.height+=int32(px(extra))}
  if bold{lf.weight=600}
  if under{lf.underline=1}
  h,_,_:=createFontIndirect.Call(uintptr(unsafe.Pointer(&lf)))
  if h!=0{return h}
  weight:=400;if bold{weight=600}
  underline:=uintptr(0);if under{underline=1}
  return makeFont(12+extra,weight,underline)
 }
 font=newFont(base,0,false,false)
 smallFont=newFont(base,0,false,false)
 linkFont=newFont(base,0,false,true)
 brandFont=newFont(base,0,true,false)
 titleFont=newFont(base,2,true,false)
 statusFont=newFont(base,4,true,false)
 layoutDPI=scale
 dc,_,_:=getDC.Call(0)
 if dc!=0{
  h:=measure(dc,font,"Ag",px(400))
  // Honour larger system text by increasing the logical minimum layout.
  if factor:=(96*h+15)/16;factor>layoutDPI{layoutDPI=factor}
  releaseDC.Call(0,dc)
 }
}

// Calculate text height with the exact selected native font and width. A
// read-only scrolling field replaces a label if an exceptional message is
// larger than its available block.
func measure(dc,f uintptr,s string,width int)int{
 if s==""||width<=0{return 0}
 old,_,_:=selectObject.Call(dc,f)
 r:=rectangle{Right:int32(width)}
 drawText.Call(dc,uintptr(unsafe.Pointer(w(s))),^uintptr(0),uintptr(unsafe.Pointer(&r)),0x400|0x10|0x800|0x2000)
 selectObject.Call(dc,old)
 return int(r.Bottom-r.Top)
}

type uiRect struct{x,y,w,h int}
type layoutSpec struct{
 width,height,dpi int
 statusHeight,detailHeight,titleHeight,bodyHeight int
 operations,adb,link,log,msc bool
 tool int // 0 legacy test/connection, 2 dashboard, 3 monitor, 4 SD
}
func units(n,dpi int)int{return (n*dpi+48)/96}
func bounded(n,lo,hi int)int{
 if n<lo{return lo}
 if n>hi{return hi}
 return n
}

// One flow layout for both wizard pages. Geometry is deliberately independent
// of HWNDs so it can be checked for intersections and clipping in tests.
func makeLayout(s layoutSpec)map[string]uiRect{
 u:=func(n int)int{return units(n,s.dpi)}
 width,height:=s.width,s.height
 m,gap:=u(20),u(10)
 content:=width-2*m
 if content<1{content=1}
 out:=map[string]uiRect{}
 put:=func(name string,x,y,w,h int){out[name]=uiRect{x,y,max(1,w),max(1,h)}}
 footer:=height-u(48)
 nav:=footer-u(44)
 put("rule2",m,footer,content,1)
 put("ifbrand",m,footer+u(4),u(140),u(38))
 put("chatbrand",m+u(150),footer+u(4),u(144),u(38))
 put("version",width-m-u(85),footer+u(14),u(85),u(22))
 if s.operations{put("back",m,nav,u(94),u(30))}else{put("next",width-m-u(112),nav,u(112),u(30))}
 y:=m
 top:=bounded(s.statusHeight+u(5),u(28),u(52))
 put("status",m,y,content-u(86)-gap,top)
 put("lang",width-m-u(86),y,u(86),u(28))
 y+=top+u(6)
 detail:=bounded(s.detailHeight+u(5),u(38),u(72))
 put("detail",m,y,content,detail)
 y+=detail+u(12)
 put("rule1",m,y,content,1)
 y+=u(15)
 heading:=bounded(s.titleHeight+u(5),u(22),u(40))
 put("instructions",m,y,content,heading)
 y+=heading+u(8)
 if s.tool==2{
  bw:=(content-gap)/2
  put("monitor",m,y,bw,u(32));put("sd",m+bw+gap,y,content-bw-gap,u(32))
  y+=u(32)+gap
  put("poweroff",m,y,bw,u(32));put("restart",m+bw+gap,y,content-bw-gap,u(32))
  y+=u(32)+gap
  put("usbtest",m,y,bw,u(32));put("bulk",m+bw+gap,y,content-bw-gap,u(32));y+=u(32)+gap
  put("ledinfo",m,y,bw,u(32));y+=u(32)+u(8)
 }else if s.tool==7{
  put("ledenable",m,y,content,u(30));y+=u(30)+u(8)
  bw:=(content-gap)/2
  for i:=range ledLegend{
   x:=m+(i%2)*(bw+gap)
   put(ledLegendName(i,true),x,y,u(20),u(22))
   put(ledLegendName(i,false),x+u(24),y,bw-u(24),u(22))
   if i%2==1{y+=u(24)}
  }
  y+=u(6)
 }else if s.tool==5{
  put("ramradio",m,y,u(140),u(24));put("sdradio",m+u(150),y,u(190),u(24))
  put("ramlabel",m+u(350),y+u(3),u(58),u(20));put("ramsize",m+u(410),y,u(105),u(24))
  y+=u(28)
  put("ramro",m,y,u(140),u(24));put("ramfill",m+u(150),y,u(275),u(24))
  y+=u(28)+u(5)
  bw:=(content-gap)/2;put("runusbtest",m,y,bw,u(32));put("mscexit",m+bw+gap,y,content-bw-gap,u(32));y+=u(32)+u(12)
 }else if s.tool==6{
  bw:=(content-gap)/2;put("runbulk",m,y,bw,u(32));put("bulkexit",m+bw+gap,y,content-bw-gap,u(32));y+=u(32)+u(12)
 }else if s.tool==3||s.tool==4{
  name:="monitor";if s.tool==4{name="runsd"};if s.tool==5{name="runusbtest"}
  put(name,m,y,min(content,u(218)),u(32))
  y+=u(32)+u(12)
 }else if s.operations{
  bw:=(content-2*gap)/3
  put("monitor",m,y,bw,u(32))
  put("poweroff",m+bw+gap,y,bw,u(32))
  put("restart",m+2*(bw+gap),y,content-2*(bw+gap),u(32))
  y+=u(32)+u(12)
 }else if s.msc{
  put("mscexit",m,y,min(content,u(275)),u(32));y+=u(32)+u(8)
 }else if s.adb{
  put("reboot",m,y,u(218),u(32))
  y+=u(32)+u(8)
 }
 if s.link{
  put("recommendationLink",m,y,content,u(25))
  y+=u(25)+u(8)
 }
 free:=max(1,nav-u(12)-y)
 if s.log{
  // Preserve a readable summary and separate the journal with a real gap.
  // Very long error messages can scroll independently of the journal.
  body:=bounded(s.bodyHeight+u(6),min(u(65),free/2),max(1,free-u(64)-gap))
  put("body",m,y,content,body)
  y+=body+gap
  name:="powerlog";if s.tool==4{name="sdlog"};if s.tool==5{name="usbtestlog"};if s.tool==6{name="bulklog"}
  put(name,m,y,content,max(1,nav-u(12)-y))
 }else{
  put("body",m,y,content,free)
 }
 return out
}
func placeRect(name string,r uiRect){
 if old,ok:=placed[name];ok&&old==r{return}
 placed[name]=r
 h:=r.h;if name=="ramsize"{h+=units(100,layoutDPI)} // height includes dropdown list
 move.Call(controls[name],uintptr(r.x),uintptr(r.y),uintptr(r.w),uintptr(h),1)
}
func placeText(name,scroll,value string,r uiRect,needed int){
 useScroll:=needed+units(3,layoutDPI)>r.h
 visible(name,!useScroll);visible(scroll,useScroll)
 if useScroll{
  if overflowText[scroll]!=value{text(scroll,value);overflowText[scroll]=value}
  placeRect(scroll,r)
 }else{placeRect(name,r)}
}
func layoutUI(){
 if !uiReady{return}
 var client rectangle
 getRect.Call(mainWindow,uintptr(unsafe.Pointer(&client)))
 width,height:=int(client.Right),int(client.Bottom)
 if width<=0||height<=0{return}
 u:=func(n int)int{return units(n,layoutDPI)}
 inner:=width-u(40)
 dc,_,_:=getDC.Call(mainWindow)
 if dc==0{return}
 v:=renderedView
 s:=layoutSpec{width:width,height:height,dpi:layoutDPI,
  statusHeight:measure(dc,statusFont,v.status,inner-u(96)),
  detailHeight:measure(dc,font,v.detail,inner),
  titleHeight:measure(dc,titleFont,v.heading,inner),
  bodyHeight:measure(dc,font,v.body,inner),
  operations:page>1,tool:page,adb:v.adbAction,link:v.linkURL!="",log:renderedLog,msc:page==1&&(last.state==stateMSC||last.state==stateMSCParent||last.state==stateMSCParentTimeout||mscEjectActive||mscEjectWaiting)}
 releaseDC.Call(mainWindow,dc)
 plan:=makeLayout(s)
 for name,r:=range plan{
  switch name{
  case "detail":placeText(name,"detailScroll",v.detail,r,s.detailHeight)
  case "body":placeText(name,"bodyScroll",v.body,r,s.bodyHeight)
  default:placeRect(name,r)
  }
 }
}
func clientSize(w,h int)rectangle{
 r:=rectangle{Right:int32(units(w,layoutDPI)),Bottom:int32(units(h,layoutDPI))}
 rect.Call(uintptr(unsafe.Pointer(&r)),windowStyle,0,0)
 return r
}
