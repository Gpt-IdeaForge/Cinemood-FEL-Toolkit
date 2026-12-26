package main

import "testing"

// Read-only Windows EDIT controls get WM_CTLCOLORSTATIC, not necessarily
// WM_CTLCOLOREDIT. Exercise the actual window procedure on a real GDI DC,
// including repeated requests after a static label has set TRANSPARENT.
func TestScrollableTextOpaqueBackground(t *testing.T) {
 createCompatibleDC:=gdi.NewProc("CreateCompatibleDC")
 deleteDC:=gdi.NewProc("DeleteDC")
 getBkMode:=gdi.NewProc("GetBkMode")
 getBkColor:=gdi.NewProc("GetBkColor")
 getTextColor:=gdi.NewProc("GetTextColor")
 dc,_,_:=createCompatibleDC.Call(0)
 if dc==0{t.Fatal("CreateCompatibleDC failed")}
 defer deleteDC.Call(dc)
 oldControls,oldWhiteBrush:=controls,whiteBrush
 defer func(){controls=oldControls;whiteBrush=oldWhiteBrush}()
 controls=map[string]uintptr{"status":1,"powerlog":2,"sdlog":3,"detailScroll":4,"bodyScroll":5}
 whiteBrush,_,_=createBrush.Call(rgb(255,255,255))
 if whiteBrush==0{t.Fatal("CreateSolidBrush failed")}
 defer deleteObject.Call(whiteBrush)
 for _,message:=range []uint32{wmCtlColorStatic,wmCtlColorEdit}{
  for _,name:=range []string{"powerlog","sdlog","detailScroll","bodyScroll"}{
   // Simulate a previous static paint and an unrelated background colour
   // before Windows requests the edit's colors for another paint/scroll.
   wndProc(0,wmCtlColorStatic,dc,controls["status"])
   setBkColor.Call(dc,rgb(20,40,60))
   if got:=wndProc(0,message,dc,controls[name]);got!=whiteBrush{t.Fatalf("%s: wrong background brush",name)}
   mode,_,_:=getBkMode.Call(dc)
   bg,_,_:=getBkColor.Call(dc)
   fg,_,_:=getTextColor.Call(dc)
   if mode!=2||bg!=rgb(255,255,255)||fg!=rgb(30,46,61){
    t.Fatalf("%s: mode=%d bg=%#x fg=%#x; expected opaque white EDIT",name,mode,bg,fg)
   }
  }
 }
 wndProc(0,wmCtlColorStatic,dc,controls["status"])
 if mode,_,_:=getBkMode.Call(dc);mode!=1{t.Fatal("static labels should retain their transparent style")}
}
