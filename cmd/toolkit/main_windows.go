package main

import (
 "fmt"
 "runtime"
 "strings"
 "syscall"
 "time"
 "unsafe"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

const guide="https://github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit"
const (
 wmDestroy=2;wmSize=5;wmCommand=0x111;wmTimer=0x113;wmDeviceChange=0x219;wmSetFont=0x30;wmCtlColorStatic=0x138
 idLang=101;idRefresh=102;idGuide=103;idZadig=104;idNext=105;idBack=106
)
var(
 user=syscall.NewLazyDLL("user32.dll")
 kernel=syscall.NewLazyDLL("kernel32.dll")
 gdi=syscall.NewLazyDLL("gdi32.dll")
 shell=syscall.NewLazyDLL("shell32.dll")
 create=user.NewProc("CreateWindowExW")
 def=user.NewProc("DefWindowProcW")
 setText=user.NewProc("SetWindowTextW")
 send=user.NewProc("SendMessageW")
 show=user.NewProc("ShowWindow")
 enable=user.NewProc("EnableWindow")
 move=user.NewProc("MoveWindow")
 reg=user.NewProc("RegisterClassExW")
 getMessage=user.NewProc("GetMessageW")
 dispatch=user.NewProc("DispatchMessageW")
 translate=user.NewProc("TranslateMessage")
 rect=user.NewProc("AdjustWindowRectEx")
 postQuit=user.NewProc("PostQuitMessage")
 setTimer=user.NewProc("SetTimer")
 killTimer=user.NewProc("KillTimer")
 loadCursor=user.NewProc("LoadCursorW")
 loadIcon=user.NewProc("LoadIconW")
 module=kernel.NewProc("GetModuleHandleW")
 createFont=gdi.NewProc("CreateFontW")
 createBrush=gdi.NewProc("CreateSolidBrush")
 deleteObject=gdi.NewProc("DeleteObject")
 setBkMode=gdi.NewProc("SetBkMode")
 setTextColor=gdi.NewProc("SetTextColor")
 shellExec=shell.NewProc("ShellExecuteW")
 setDpi=user.NewProc("SetProcessDPIAware")
 getDC=user.NewProc("GetDC")
 releaseDC=user.NewProc("ReleaseDC")
 caps=gdi.NewProc("GetDeviceCaps")
 getRect=user.NewProc("GetClientRect")
 msgBox=user.NewProc("MessageBoxW")
 mainWindow uintptr
 instance uintptr
 font,smallFont,titleFont,statusFont uintptr
 whiteBrush,cardBrush uintptr
 scale=96
 english=false
 page=1
 controls=map[string]uintptr{}
 results=make(chan result,1)
 busy=false
 dirty=false
 generation uint64=0
 last result
 lastError string
 lastCompleted time.Time
)

type windowClass struct{
 Size,Style uint32
 Proc uintptr
 ClsExtra,WndExtra int32
 Instance,Icon,Cursor,Brush uintptr
 MenuName,ClassName *uint16
 IconSmall uintptr
}
type message struct{Hwnd uintptr;Message uint32;WParam,LParam uintptr;Time uint32;X,Y int32;Private uint32}
type rectangle struct{Left,Top,Right,Bottom int32}
type result struct{ generation uint64; state,detail,driver,key string; ver fel.Version; adb int }
func w(s string)*uint16{p,_:=syscall.UTF16PtrFromString(s);return p}
func tr(ru,en string)string{if english{return en};return ru}
func px(n int)int{return n*scale/96}
func rgb(r,g,b uintptr)uintptr{return r|g<<8|b<<16}
func label(name string,x,y,ww,hh int,fontHandle uintptr){
 add(name,"STATIC",0,0,x,y,ww,hh,fontHandle)
}
func button(name string,id,x,y,ww,hh int){
 add(name,"BUTTON",0x00010000|0x00000000,id,x,y,ww,hh,font)
}
func add(name,kind string,style uintptr,id,x,y,ww,hh int,f uintptr){
 h,_,_:=create.Call(0,uintptr(unsafe.Pointer(w(kind))),uintptr(unsafe.Pointer(w(""))),0x50000000|style,uintptr(px(x)),uintptr(px(y)),uintptr(px(ww)),uintptr(px(hh)),mainWindow,uintptr(id),instance,0)
 controls[name]=h
 send.Call(h,wmSetFont,f,1)
}
func text(name,s string){setText.Call(controls[name],uintptr(unsafe.Pointer(w(s))))}
func visible(name string,b bool){n:=uintptr(0);if b{n=5};show.Call(controls[name],n)}
func enabled(name string,b bool){n:=uintptr(0);if b{n=1};enable.Call(controls[name],n)}
func makeFont(size,weight int)uintptr{
 h,_,_:=createFont.Call(uintptr(-px(size)),0,0,0,uintptr(weight),0,0,0,1,0,0,5,0,uintptr(unsafe.Pointer(w("Segoe UI"))));return h
}
func initUI(){
 label("brand",28,16,590,26,titleFont)
 button("lang",idLang,706,19,80,32)
 label("step",28,57,750,26,smallFont)
 label("heading",28,88,750,37,titleFont)
 label("sub",28,130,750,42,font)
 // Flat status section with a distinct native background.
 label("status",28,184,758,35,statusFont)
 label("detail",28,223,758,67,font)
 label("instructions",28,305,758,26,statusFont)
 label("body",28,343,758,168,font)
 button("refresh",idRefresh,28,525,165,36)
 button("guide",idGuide,205,525,212,36)
 button("zadig",idZadig,429,525,125,36)
 button("next",idNext,646,525,140,36)
 button("back",idBack,28,525,140,36)
 label("footer",28,583,758,38,smallFont)
 render()
 startScan(false)
 setTimer.Call(mainWindow,1,500,0)
}
func render(){
 text("brand","Cinemood FEL Toolkit")
 text("lang",tr("English","Русский"))
 text("step",tr("ПОДКЛЮЧЕНИЕ   /   ОПЕРАЦИИ","CONNECTION   /   OPERATIONS"))
 text("heading",tr("Подключите кубик в режиме FEL","Connect your projector in FEL mode"))
 text("sub",tr("Программа проверит соединение через USB. Данные на карте не изменяются.","The application verifies the USB connection. Card contents are not modified."))
 text("refresh",tr("Проверить снова","Check again"))
 text("guide",tr("Инструкция FEL","FEL guide"))
 text("zadig","Zadig")
 text("next",tr("Далее  ›","Next  ›"))
 text("back",tr("‹  Назад","‹  Back"))
 text("footer",tr("IdeaForge   •   Создано при помощи ChatGPT    |    v0.1.0 preview","IdeaForge   •   Developed with ChatGPT    |    v0.1.0 preview"))
 r:=last
 ready:=r.state=="ready"&&!dirty
 if page==2&&!ready{page=1}
 visible("back",page==2);visible("refresh",page==1);visible("next",page==1)
 enabled("next",ready&&!busy)
 if page==2 {
  text("step",tr("ПОДКЛЮЧЕНИЕ   /   ОПЕРАЦИИ  (2/2)","CONNECTION   /   OPERATIONS  (2/2)"))
  text("heading",tr("Подключение установлено","Connection established"))
  text("sub",tr("FEL готов к следующему этапу разработки.","FEL is ready for the next development stage."))
 }
 var status,detail,body string
 switch r.state {
 case "ready":
  status=tr("●  FEL доступен · Allwinner A33","●  FEL connected · Allwinner A33")
  detail=fmt.Sprintf("USB 1F3A:EFE8  |  WinUSB  |  SoC 0x%04X  |  FEL %d\r\nScratchpad: 0x%08X",r.ver.SoC,r.ver.Protocol,r.ver.Scratchpad)
  body=tr("Соединение подтверждено ответом BootROM.\r\nМожно перейти далее. Наличие SD-карты не требуется.\r\nМодель платы CINEMOOD пока не проверена; команды записи отключены.","The BootROM response confirms the connection.\r\nYou can continue. An SD card is not required.\r\nThe CINEMOOD board model is not yet verified; write commands are disabled.")
 case "driver":
  status=tr("●  FEL обнаружен — требуется WinUSB","●  FEL detected — WinUSB required")
  detail=tr("USB 1F3A:EFE8  |  Драйвер: ","USB 1F3A:EFE8  |  Driver: ")+r.driver
  body=tr("1. Запустите Zadig и включите Options → List All Devices.\r\n2. Выберите ТОЛЬКО устройство с USB ID 1F3A:EFE8.\r\n3. Выберите WinUSB и установите драйвер.\r\n4. Закройте Zadig; при необходимости переподключите USB.","1. Open Zadig and select Options → List All Devices.\r\n2. Select ONLY the device with USB ID 1F3A:EFE8.\r\n3. Select WinUSB and install the driver.\r\n4. Close Zadig; reconnect USB if needed.")
 case "error":
  status=tr("●  FEL обнаружен — проверка не удалась","●  FEL detected — verification failed")
  detail="USB 1F3A:EFE8  |  WinUSB\r\n"+r.detail
  body=tr("Закройте sunxi-fel и другие утилиты FEL.\r\nПроверьте установку WinUSB, кабель и USB-порт.\r\nПосле переподключения повторите проверку.\r\nНе заменяйте драйверы других устройств.","Close sunxi-fel and any other FEL utilities.\r\nCheck WinUSB installation, cable and USB port.\r\nReconnect USB and check again.\r\nDo not replace drivers for unrelated devices.")
 case "unsupported":
  status=tr("●  FEL отвечает — процессор/протокол не поддержан","●  FEL responding — unsupported chip/protocol")
  detail=fmt.Sprintf("USB 1F3A:EFE8  |  WinUSB  |  SoC 0x%04X  |  FEL %d",r.ver.SoC,r.ver.Protocol)
  body=tr("Эта версия поддерживает только Allwinner A33 (0x1667), FEL 1.\r\nПодключите совместимый кубик. Никаких записей не выполнено.","This version supports only Allwinner A33 (0x1667), FEL 1.\r\nConnect a compatible projector. Nothing was written.")
 case "multiple":
  status=tr("●  Обнаружено несколько устройств FEL","●  Multiple FEL devices detected")
  detail="USB 1F3A:EFE8"
  body=tr("Отключите остальные устройства Allwinner.\r\nПрограмма не выбирает устройство автоматически.","Disconnect the other Allwinner devices.\r\nThe application will not select a target automatically.")
 case "adb":
  status=tr("●  Обнаружен интерфейс ADB — FEL ещё не активен","●  ADB interface detected — FEL is not active")
  detail=tr("Модель устройства и авторизация ADB пока не проверены.","Device model and ADB authorization have not been verified.")
  body=tr("Войти в FEL можно через авторизованный ADB: adb reboot efex.\r\nВстроенное управление ADB появится позднее.\r\nИли используйте кнопки: выключите кубик, зажмите «Вправо»,\r\nподключите USB, включите и трижды коротко нажмите Power.","Use authorized ADB to enter FEL: adb reboot efex.\r\nBuilt-in ADB controls will be added later.\r\nOr use the buttons: shut down, hold Right, connect USB,\r\npower on, then briefly press Power three times.")
 case "scanerror":
  status=tr("●  Не удалось проверить USB","●  USB scan failed")
  detail=r.detail
  body=tr("Повторите проверку. Если ошибка сохраняется, перезапустите программу.","Check again. If the error persists, restart the application.")
 case "none":
  status=tr("○  Устройство FEL не подключено","○  No FEL device connected")
  detail=tr("Ожидается USB 1F3A:EFE8. Проверка выполняется автоматически.","Waiting for USB 1F3A:EFE8. Checking automatically.")
  body=tr("1. Выключите кубик и отсоедините USB. Зажмите «Вправо».\r\n2. Удерживая кнопку, подключите USB к ПК.\r\n3. Включите кубик и трижды коротко нажмите Power.\r\n4. Подождите и отпустите «Вправо».\r\nБез SD-карты FEL может активироваться сразу при подключении USB.","1. Shut down the projector and unplug USB. Hold Right.\r\n2. Keep holding Right and connect USB to the PC.\r\n3. Power on, then press Power briefly three times.\r\n4. Wait and release Right.\r\nWithout an SD card, connecting USB may enter FEL immediately.")
 default:
  status=tr("○  Проверяем USB…","○  Checking USB…")
  body=tr("Подключите кубик USB-кабелем передачи данных.","Connect the projector with a USB data cable.")
 }
 if busy&&dirty{status=tr("○  Проверяем USB…","○  Checking USB…");detail=""}
 text("status",status);text("detail",detail)
 text("instructions",tr("Что делать дальше","What to do next"))
 if page==2{
  body=tr("Сохранение образа, восстановление, USB-диск и диагностика карты — в разработке.\r\nВ этой версии доступна только проверка соединения.\r\nВернитесь назад для проверки другого устройства.","Image backup, restore, USB disk and card diagnostics are in development.\r\nThis version supports connection verification only.\r\nGo back to check another device.")
 }
 text("body",body)
}
func scan(blocked string)result{
 inv,e:=winusb.Scan()
 if e!=nil{return result{state:"scanerror",detail:e.Error()}}
 if len(inv.FEL)==0{if inv.ADB>0{return result{state:"adb",adb:inv.ADB}};return result{state:"none"}}
 if len(inv.FEL)>1{return result{state:"multiple"}}
 d:=inv.FEL[0]
 key:=d.Instance+"|"+d.Service+"|"+strings.Join(d.GUIDs,",")
 r:=result{key:key,driver:d.Service}
 if !strings.EqualFold(d.Service,"WinUSB"){
  r.state="driver";if r.driver==""{r.driver="—"};return r
 }
 // No automatic retries after a failed FEL transaction; wait for removal or explicit recheck.
 if blocked==key{return result{state:"blocked",key:key,driver:d.Service}}
 t,e:=winusb.Open(d);if e!=nil{r.state="error";r.detail=e.Error();return r}
 defer t.Close()
 v,e:=fel.QueryVersion(t)
 if e!=nil{r.state="error";r.detail=e.Error();return r}
 r.ver=v
 if v.Supported(){r.state="ready"}else{r.state="unsupported"}
 return r
}
func startScan(force bool){
 if busy{if force{dirty=true};return}
 busy=true
 if force{lastError="";dirty=true}
 block:=lastError
 g:=generation
 go func(){
  r:=scan(block);r.generation=g;results<-r
 }()
 render()
}
func tick(){
 select{
 case r:=<-results:
  busy=false
  if r.generation!=generation{startScan(true);return}
  if r.state=="blocked"&&r.key==last.key{r=last}
  if r.state=="error"{lastError=r.key}else if r.state!="blocked"&&r.key!=lastError{lastError=""}
  last=r
  lastCompleted=time.Now()
  if dirty{dirty=false}
  render()
 default:
 }
 if !busy&&time.Since(lastCompleted)>2*time.Second{startScan(false)}
}
func openURL(url string){
 r,_,_:=shellExec.Call(mainWindow,uintptr(unsafe.Pointer(w("open"))),uintptr(unsafe.Pointer(w(url))),0,0,1)
 if r<=32{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(url))),uintptr(unsafe.Pointer(w(tr("Откройте ссылку вручную","Open the link manually")))),0)}
}
func wndProc(h uintptr,m uint32,wp,lp uintptr)uintptr{
 switch m{
 case wmDestroy:
  killTimer.Call(h,1);postQuit.Call(0);return 0
 case wmTimer:
  tick();return 0
 case wmDeviceChange:
  // Invalidate immediately and let the next scan verify the current connection.
  generation++;last=result{};lastError="";page=1;dirty=true
  render()
  if !busy{startScan(true)}
  return 0
 case wmCommand:
  switch wp&0xffff{
  case idLang:english=!english;render()
  case idRefresh:if !busy{startScan(true)}
  case idGuide:
   url:=guide;if english{url+="/blob/main/README.en.md"};openURL(url)
  case idZadig:openURL("https://zadig.akeo.ie/")
  case idNext:if last.state=="ready"&&!dirty&&!busy{page=2;render()}
  case idBack:page=1;render()
  }
  return 0
 case wmCtlColorStatic:
  setBkMode.Call(wp,1)
  color:=rgb(30,46,61)
  if lp==controls["status"]{
   if last.state=="ready"&&!dirty{color=rgb(0,119,89)}else if last.state=="error"||last.state=="driver"||last.state=="unsupported"{color=rgb(161,82,0)}else{color=rgb(37,95,148)}
  }
  if lp==controls["footer"]||lp==controls["step"]{color=rgb(88,105,120)}
  setTextColor.Call(wp,color)
  return whiteBrush
 }
 r,_,_:=def.Call(h,uintptr(m),wp,lp);return r
}
func main(){
 runtime.LockOSThread()
 setDpi.Call()
 dc,_,_:=getDC.Call(0)
 if dc!=0{n,_,_:=caps.Call(dc,88);if n>=96&&n<=384{scale=int(n)};releaseDC.Call(0,dc)}
 instance,_,_=module.Call(0)
 whiteBrush,_,_=createBrush.Call(rgb(255,255,255))
 font=makeFont(17,400);smallFont=makeFont(14,400);titleFont=makeFont(24,600);statusFont=makeFont(20,600)
 cursor,_,_:=loadCursor.Call(0,32512)
 icon,_,_:=loadIcon.Call(0,32512)
 name:=w("IdeaForgeCinemoodFEL")
 wc:=windowClass{Style:3,Proc:syscall.NewCallback(wndProc),Instance:instance,Cursor:cursor,Icon:icon,IconSmall:icon,Brush:whiteBrush,ClassName:name}
 wc.Size=uint32(unsafe.Sizeof(wc))
 r,_,_:=reg.Call(uintptr(unsafe.Pointer(&wc)))
 if r==0{msgBox.Call(0,uintptr(unsafe.Pointer(w("Cannot register window"))),uintptr(unsafe.Pointer(w("Cinemood FEL Toolkit"))),16);return}
 const style=0x00CA0000 // caption, system menu, minimize box; fixed logical layout
 bounds:=rectangle{Right:int32(px(814)),Bottom:int32(px(625))}
 rect.Call(uintptr(unsafe.Pointer(&bounds)),style,0,0)
 mainWindow,_,_=create.Call(0,uintptr(unsafe.Pointer(name)),uintptr(unsafe.Pointer(w("Cinemood FEL Toolkit"))),style,0x80000000,0x80000000,uintptr(bounds.Right-bounds.Left),uintptr(bounds.Bottom-bounds.Top),0,0,instance,0)
 if mainWindow==0{msgBox.Call(0,uintptr(unsafe.Pointer(w("Cannot create window"))),uintptr(unsafe.Pointer(w("Cinemood FEL Toolkit"))),16);return}
 initUI()
 show.Call(mainWindow,5)
 var msg message
 for{r,_,_:=getMessage.Call(uintptr(unsafe.Pointer(&msg)),0,0,0);if int32(r)<=0{break};translate.Call(uintptr(unsafe.Pointer(&msg)));dispatch.Call(uintptr(unsafe.Pointer(&msg)))}
 for _,f:=range []uintptr{font,smallFont,titleFont,statusFont,whiteBrush}{if f!=0{deleteObject.Call(f)}}
}
