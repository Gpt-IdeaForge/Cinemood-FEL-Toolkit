package main

import (
 "fmt"
 "runtime"
 "strings"
 "syscall"
 "time"
 "unsafe"

 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/fel"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/adbserver"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/adbwire"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/buildinfo"
 "github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit/internal/winusb"
)

const guide="https://github.com/Gpt-IdeaForge/Cinemood-FEL-Toolkit"
var appVersion=buildinfo.Version
var windowTitle="Cinemood FEL Toolkit v"+appVersion
const (
 wmDestroy=2;wmCommand=0x111;wmTimer=0x113;wmDeviceChange=0x219;wmSetFont=0x30;wmCtlColorStatic=0x138;wmDrawItem=0x2b;wmSetCursor=0x20
 idLang=101;idLink=102;idNext=105;idBack=106;idLogo=107;idChatLogo=108;idReboot=109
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
 drawText=user.NewProc("DrawTextW")
 fillRect=user.NewProc("FillRect")
 drawFocus=user.NewProc("DrawFocusRect")
 setCursor=user.NewProc("SetCursor")
 invalidate=user.NewProc("InvalidateRect")
 selectObject=gdi.NewProc("SelectObject")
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
 font,smallFont,titleFont,statusFont,linkFont,brandFont uintptr
 whiteBrush,ruleBrush uintptr
 handCursor uintptr
 activeURL string
 activeADB bool
 rebootPending bool
 transitionUntil time.Time
 rebootResults=make(chan rebootResult,1)
 advancePending bool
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
type drawItem struct {
 CtlType, CtlID, ItemID, ItemAction, ItemState uint32
 Hwnd, HDC uintptr
 Rect rectangle
 ItemData uintptr
}
type result struct{ generation uint64; state,detail,driver,key,serial string; ver fel.Version; adb int; problem uint32; nativeADB bool }
type rebootResult struct{ sent bool; err error }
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
// A keyboard-accessible native control rendered as an inline text link, not a command button.
func link(name string,id,x,y,ww,hh int){
 add(name,"BUTTON",0x00010000|0x0000000b,id,x,y,ww,hh,linkFont)
}
func place(name string,x,y,ww,hh int){
 move.Call(controls[name],uintptr(px(x)),uintptr(px(y)),uintptr(px(ww)),uintptr(px(hh)),1)
}
func add(name,kind string,style uintptr,id,x,y,ww,hh int,f uintptr){
 h,_,_:=create.Call(0,uintptr(unsafe.Pointer(w(kind))),uintptr(unsafe.Pointer(w(""))),0x50000000|style,uintptr(px(x)),uintptr(px(y)),uintptr(px(ww)),uintptr(px(hh)),mainWindow,uintptr(id),instance,0)
 controls[name]=h
 send.Call(h,wmSetFont,f,1)
}
func text(name,s string){setText.Call(controls[name],uintptr(unsafe.Pointer(w(s))));if name=="lang"||name=="recommendationLink"||name=="back"{invalidate.Call(controls[name],0,0)}}
func visible(name string,b bool){n:=uintptr(0);if b{n=5};show.Call(controls[name],n)}
func enabled(name string,b bool){n:=uintptr(0);if b{n=1};enable.Call(controls[name],n)}
func makeFont(size,weight int,underline uintptr)uintptr{
 h,_,_:=createFont.Call(uintptr(-px(size)),0,0,0,uintptr(weight),0,underline,0,1,0,0,5,0,uintptr(unsafe.Pointer(w("Segoe UI"))));return h
}
func initUI(){
 label("status",26,24,638,34,statusFont)
 link("lang",idLang,678,23,105,34)
 label("detail",27,67,756,68,font)
 label("rule1",26,145,756,1,smallFont)
 label("instructions",27,169,756,29,titleFont)
 link("recommendationLink",idLink,27,209,740,29)
 button("reboot",idReboot,27,207,259,40)
 label("body",27,244,756,180,font)
 button("next",idNext,641,433,141,39)
 link("back",idBack,27,433,120,39)
 label("rule2",26,488,756,1,smallFont)
 // Both user-provided artwork files are built into accessible clickable
 // owner-drawn buttons. Clicking either icon or caption opens its website.
 add("ifbrand","BUTTON",0x0001000b,idLogo,26,493,177,49,brandFont)
 add("chatbrand","BUTTON",0x0001000b,idChatLogo,226,493,177,49,brandFont)
 label("version",692,509,94,25,smallFont)
 render()
 startScan(false)
 setTimer.Call(mainWindow,1,500,0)
}

type connectionView struct { status,detail,heading,body,linkText,linkURL string; adbAction,adbEnabled bool }
func viewFor(r result) connectionView {
 var v connectionView
 switch r.state {
 case "ready":
  v.status=tr("●  FEL с драйвером · Allwinner A33","●  FEL with driver · Allwinner A33")
  v.detail=fmt.Sprintf("USB 1F3A:EFE8  |  WinUSB  |  SoC 0x%04X  |  FEL %d\r\nScratchpad: 0x%08X",r.ver.SoC,r.ver.Protocol,r.ver.Scratchpad)
  v.heading=tr("Устройство готово","Device ready")
  v.body=tr("Соединение подтверждено ответом BootROM.\r\nНажмите «Далее», чтобы перейти к операциям.\r\nНаличие SD-карты не требуется.\r\nМодель платы CINEMOOD пока не проверена; команды записи отключены.","The BootROM response confirms the connection.\r\nClick Next to continue to operations.\r\nAn SD card is not required.\r\nThe CINEMOOD board model is not yet verified; writes are disabled.")
 case "driver":
  v.status=tr("●  FEL без драйвера WinUSB","●  FEL without WinUSB driver")
  v.detail=tr("USB 1F3A:EFE8  |  Драйвер: ","USB 1F3A:EFE8  |  Driver: ")+r.driver
  if r.problem!=0{v.detail+=fmt.Sprintf("  |  Windows: %d",r.problem)}
  v.heading=tr("Установите драйвер WinUSB","Install the WinUSB driver")
  v.linkText=tr("Скачать Zadig с официального сайта  ↗","Download Zadig from the official website  ↗")
  v.linkURL="https://zadig.akeo.ie/"
  v.body=tr("1. Запустите Zadig и включите Options → List All Devices.\r\n2. Выберите ТОЛЬКО устройство с USB ID 1F3A:EFE8.\r\n3. Выберите WinUSB и нажмите Install Driver / Replace Driver.\r\n4. Закройте Zadig; при необходимости переподключите USB.\r\nСтатус обновится автоматически.","1. Open Zadig and select Options → List All Devices.\r\n2. Select ONLY the device with USB ID 1F3A:EFE8.\r\n3. Select WinUSB and click Install Driver / Replace Driver.\r\n4. Close Zadig; reconnect USB if needed.\r\nThe status updates automatically.")
 case "openerror","error":
  v.status=tr("●  FEL с драйвером · нет ответа","●  FEL with driver · no response")
  v.detail="USB 1F3A:EFE8  |  WinUSB\r\n"+r.detail
  v.heading=tr("Проверьте USB-подключение","Check the USB connection")
  v.linkText=tr("Инструкция по установке WinUSB  ↗","WinUSB installation guide  ↗")
  v.linkURL=guide+"/blob/main/README.md"
  if english{v.linkURL=guide+"/blob/main/README.en.md"}
  v.body=tr("Закройте sunxi-fel и другие утилиты FEL.\r\nПроверьте WinUSB, кабель и USB-порт.\r\nНе заменяйте драйверы других устройств.","Close sunxi-fel and any other FEL utilities.\r\nCheck WinUSB, cable and USB port.\r\nDo not replace drivers for unrelated devices.")
  if r.state=="error"{
   v.body+=tr("\r\nПереподключите кубик: программа проверит FEL автоматически.","\r\nReconnect the projector: FEL will be checked automatically.")
  }else{
   v.body+=tr("\r\nПосле освобождения устройства проверка продолжится автоматически.","\r\nVerification resumes automatically when the device is available.")
  }
 case "unsupported":
  v.status=tr("●  FEL отвечает · процессор не поддержан","●  FEL responding · unsupported chip/protocol")
  v.detail=fmt.Sprintf("USB 1F3A:EFE8  |  WinUSB  |  SoC 0x%04X  |  FEL %d",r.ver.SoC,r.ver.Protocol)
  v.heading=tr("Подключите поддерживаемый кубик","Connect a supported projector")
  v.body=tr("Эта версия поддерживает только Allwinner A33 (0x1667), FEL 1.\r\nНикаких записей не выполнено.","This version supports only Allwinner A33 (0x1667), FEL 1.\r\nNothing was written.")
 case "multiple":
  v.status=tr("●  Обнаружено несколько устройств FEL","●  Multiple FEL devices detected")
  v.detail="USB 1F3A:EFE8"
  v.heading=tr("Оставьте подключённым только кубик","Keep only the projector connected")
  v.body=tr("Отключите остальные устройства Allwinner.\r\nПрограмма не выбирает устройство автоматически.","Disconnect the other Allwinner devices.\r\nThe application will not select a target automatically.")
 case "adb_verified":
  v.status=tr("●  ADB подключён · CINEMOOD","●  ADB connected · CINEMOOD")
  v.detail=tr("Cubic · ADB авторизован · локальный ADB-сервер","Cubic · ADB authorized · local ADB server")
  v.heading=tr("Переведите кубик в FEL","Switch the projector to FEL")
  v.adbAction=true;v.adbEnabled=true
  v.body=tr("Нажмите кнопку. После подтверждения программа отправит команду\r\nперезагрузки в FEL и автоматически обнаружит новый режим.\r\nКоманда проверена на прошивке PC_USER.","Click the button. After confirmation the application will send the\r\nFEL reboot request and automatically detect the new mode.\r\nThe command was previously verified on PC_USER firmware.")
 case "adb","adb_auth","adb_offline","adb_multiple":
  v.status=tr("●  ADB подключён","●  ADB connected")
  if r.state=="adb_auth"{v.status=tr("●  ADB · требуется авторизация","●  ADB · authorization required")}
  if r.state=="adb_offline"{v.status=tr("●  ADB · устройство offline","●  ADB · device offline")}
  if r.state=="adb_multiple"{v.status=tr("●  Подключено несколько устройств ADB","●  Multiple ADB devices connected")}
  v.detail=r.detail
  if v.detail==""{v.detail=tr("USB-интерфейс ADB обнаружен. Модель/авторизация не проверены.","ADB USB interface detected. Model/authorization not verified.")}
  v.heading=tr("Переведите кубик в FEL","Switch the projector to FEL")
  v.adbAction=true;v.adbEnabled=r.nativeADB
  if r.nativeADB{
   v.body=tr("Нажмите кнопку для автоматического входа в FEL.\r\nСначала программа проверит модель кубика и авторизацию ADB.\r\nЕсли Android запросит разрешение на отладку по USB, подтвердите его.","Click the button to enter FEL automatically.\r\nThe application first verifies the projector model and ADB authorization.\r\nIf Android requests USB debugging authorization, approve it.")
  }else if r.state=="adb_auth"{
   v.body=tr("Подтвердите авторизацию отладки по USB на кубике. Кнопка станет активной\r\nпосле подтверждения модели и авторизации.","Approve USB debugging authorization on the projector. The button will become\r\navailable after the model and authorization are verified.")
  }else if r.state=="adb_offline"{
   v.body=tr("Переподключите USB и дождитесь авторизованного ADB.\r\nКнопка станет активной после восстановления связи.","Reconnect USB and wait for authorized ADB.\r\nThe button becomes available when the connection is restored.")
  }else if r.state=="adb_multiple"{
   v.body=tr("Отключите остальные Android-устройства.\r\nПрограмма не отправляет команду при неоднозначной цели.","Disconnect other Android devices.\r\nThe application does not send a command to an ambiguous target.")
  }else{
   v.body=tr("Для автоматической перезагрузки нужен доступ к ADB: рабочий\r\nWinUSB-драйвер интерфейса ADB либо авторизованный локальный ADB-сервер.\r\nПосле появления доступа кнопка станет активной.","Automatic reboot requires ADB access: a working WinUSB driver\r\nfor the ADB interface, or an authorized local ADB server.\r\nThe button becomes available when access is detected.")
  }
 case "adb_connecting":
  v.status=tr("○  Проверяем ADB и модель кубика…","○  Verifying ADB and projector model…")
  v.heading=tr("При необходимости подтвердите доступ","Approve access if requested")
  v.body=tr("Если кубик запросит авторизацию отладки по USB, подтвердите её.\r\nПерезагрузка будет отправлена только после проверки модели.\r\nНе отсоединяйте USB во время проверки.","If the projector requests USB debugging authorization, approve it.\r\nThe reboot is sent only after the model is verified.\r\nDo not unplug USB during verification.")
 case "adb_driver":
  v.status=tr("●  ADB без рабочего драйвера","●  ADB without a working driver")
  v.detail=r.detail
  v.heading=tr("Установите подходящий драйвер ADB","Install the appropriate ADB driver")
  v.linkText=tr("Руководство по USB-драйверам Android  ↗","Android USB driver guide  ↗")
  v.linkURL="https://developer.android.com/studio/run/oem-usb"
  v.body=tr("Это интерфейс ADB, не FEL. Не заменяйте его драйвером FEL.\r\nУстановите подходящий драйвер ADB либо войдите в FEL кнопками:\r\nвыключите кубик, зажмите «Вправо», подключите USB,\r\nвключите и трижды коротко нажмите Power.","This is an ADB interface, not FEL. Do not replace it with a FEL driver.\r\nInstall the appropriate ADB driver or enter FEL with buttons:\r\nshut down, hold Right, connect USB, power on,\r\nthen briefly press Power three times.")
 case "unknown":
  v.status=tr("●  Подключено неопознанное USB-устройство","●  Unidentified USB device connected")
  v.detail=r.detail
  v.heading=tr("Проверьте устройство в Диспетчере устройств","Check the device in Device Manager")
  v.linkText=tr("Открыть Диспетчер устройств  ↗","Open Device Manager  ↗")
  v.linkURL="device-manager"
  v.body=tr("Windows обнаружила USB-устройство с проблемой драйвера или связи.\r\nЭто может быть не кубик. Проверьте ИД оборудования.\r\nWinUSB для FEL устанавливайте ТОЛЬКО для 1F3A:EFE8.\r\nЕсли ИД отличается, проверьте кабель и войдите в FEL кнопками.","Windows detected a USB device with a driver or connection problem.\r\nIt may not be the projector. Check its hardware IDs.\r\nInstall FEL WinUSB ONLY for 1F3A:EFE8.\r\nIf the ID differs, check the cable and enter FEL with buttons.")
 case "transition":
  v.status=tr("○  Перезагрузка · ожидаем FEL","○  Rebooting · waiting for FEL")
  v.heading=tr("Дождитесь переподключения USB","Wait for USB to reconnect")
  v.body=tr("Программа обнаружит новый режим автоматически.\r\nНе отключайте кабель, пока кубик перезагружается.","The application detects the new mode automatically.\r\nDo not unplug the cable while the projector is rebooting.")
 case "scanerror":
  v.status=tr("●  Не удалось проверить USB","●  USB scan failed")
  v.detail=r.detail
  v.heading=tr("Дождитесь следующей проверки","Wait for the next check")
  v.body=tr("Проверка USB продолжится автоматически.\r\nЕсли ошибка сохраняется, перезапустите программу.","USB scanning continues automatically.\r\nIf the error persists, restart the application.")
 case "none":
  v.status=tr("○  Устройство не подключено","○  Device not connected")
  v.detail=tr("FEL, ADB и USB-устройства с ошибками не обнаружены.","No FEL, ADB or USB devices with reported problems detected.")
  v.heading=tr("Как войти в FEL","How to enter FEL")
  v.body=tr("1. Выключите кубик и отсоедините USB. Зажмите «Вправо».\r\n2. Удерживая кнопку, подключите USB к ПК.\r\n3. Включите кубик и трижды коротко нажмите Power.\r\n4. Подождите и отпустите «Вправо».\r\nБез SD-карты FEL может активироваться сразу при подключении USB.","1. Shut down the projector and unplug USB. Hold Right.\r\n2. Keep holding Right and connect USB to the PC.\r\n3. Power on, then press Power briefly three times.\r\n4. Wait and release Right.\r\nWithout an SD card, connecting USB may enter FEL immediately.")
  v.linkText=tr("Другие способы входа в FEL  ↗","Other ways to enter FEL  ↗")
  v.linkURL=guide
  if english{v.linkURL=guide+"/blob/main/README.en.md"}
 default:
  v.status=tr("○  Проверяем USB…","○  Checking USB…")
  v.heading=tr("Подключите кубик","Connect the projector")
  v.body=tr("Используйте USB-кабель с передачей данных.","Use a USB data cable.")
 }
 return v
}
func render(){
 text("lang","En / Ru")
 text("next",tr("Далее  ›","Next  ›"))
 text("back",tr("‹  Назад","‹  Back"))
 text("ifbrand","IdeaForge")
 text("chatbrand","ChatGPT")
 text("reboot",tr("Перезагрузить в FEL","Reboot into FEL"))
 text("version","v"+appVersion)
 r:=last
 ready:=r.state=="ready"&&!dirty
 if page==2&&!ready{page=1}
 visible("back",page==2);visible("next",page==1)
 // Do not flicker the button during ordinary USB polling. Clicking it always
 // requests a fresh successful VERSION response before entering page 2.
 enabled("next",ready&&!advancePending)
 if busy&&dirty{r=result{}}
 if rebootPending{r=result{state:"adb_connecting"}}else if time.Now().Before(transitionUntil)&&(r.state==""||r.state=="none"||strings.HasPrefix(r.state,"adb")){r=result{state:"transition"}}
 v:=viewFor(r)
 if page==2{
  v.heading=tr("Операции с устройством","Device operations")
  v.body=tr("Сохранение образа, восстановление, USB-диск и диагностика карты — в разработке.\r\nВ этой версии доступна только проверка соединения.","Image backup, restore, USB disk and card diagnostics are in development.\r\nThis version supports connection verification only.")
  v.linkText="";v.linkURL="";v.adbAction=false
 }
 if advancePending{
  v.heading=tr("Проверяем соединение перед переходом…","Verifying the connection before continuing…")
 }
 text("status",v.status);text("detail",v.detail)
 text("instructions",v.heading);text("body",v.body)
 activeURL=v.linkURL
 activeADB=v.adbAction&&v.adbEnabled&&!rebootPending&&!dirty
 text("recommendationLink",v.linkText)
 visible("recommendationLink",v.linkURL!="")
 visible("reboot",v.adbAction);enabled("reboot",activeADB)
 if v.adbAction{place("body",27,260,756,159)}else if v.linkURL!=""{place("body",27,243,756,174)}else{place("body",27,210,756,207)}
}

func deviceDetail(ds []winusb.Device) string{
 if len(ds)==0{return ""}
 d:=ds[0]
 // Evidence shown to the user does not include USB serial/instance suffixes.
 detail:=d.HardwareID
 if d.Name!=""{detail+="  |  "+d.Name}
 if d.Service!=""{detail+="  |  "+d.Service}
 if d.Problem!=0{detail+=fmt.Sprintf("  |  Windows: %d",d.Problem)}
 if len(ds)>1{detail+=fmt.Sprintf("  (+%d)",len(ds)-1)}
 return detail
}
func scan(blocked string)result{
 inv,e:=winusb.Scan()
 if e!=nil{return result{state:"scanerror",detail:e.Error()}}
 if len(inv.FEL)>1{return result{state:"multiple"}}
 if len(inv.FEL)==0{
  // Use PnP independently of adb.exe, and supplement it with the local
  // server if it is already running. A phone/emulator cannot be rebooted.
  server,_:=adbserver.List()
  if d,ok:=adbserver.AuthorizedCubic(server);ok{
   return result{state:"adb_verified",serial:d.Serial,adb:len(inv.ADB)}
  }
  if len(inv.ADB)>0{
   detail:=deviceDetail(inv.ADB)
   available:=false
   for _,d:=range inv.ADB{if d.Problem==0&&d.Service!=""&&(!d.StatusKnown||d.Started){available=true;break}}
   if !available{return result{state:"adb_driver",detail:detail,adb:len(inv.ADB)}}
   var candidates []adbserver.Device
   for _,d:=range server{if d.LocalCandidate(){candidates=append(candidates,d)}}
   if len(inv.ADB)>1{return result{state:"adb_multiple",detail:detail,adb:len(inv.ADB)}}
   d:=inv.ADB[0]
   native:=strings.EqualFold(d.Service,"WinUSB")&&d.Problem==0&&(!d.StatusKnown||d.Started)&&len(candidates)==0
   r:=result{state:"adb",detail:detail,adb:1,key:d.Instance,nativeADB:native}
   if len(candidates)==1{
    switch candidates[0].State{
    case "unauthorized":r.state="adb_auth"
    case "offline":r.state="adb_offline"
    }
   }
   return r
  }
  if len(inv.Unknown)>0{return result{state:"unknown",detail:deviceDetail(inv.Unknown)}}
  return result{state:"none"}
 }
 d:=inv.FEL[0]
 key:=d.Instance+"|"+d.Service+"|"+strings.Join(d.GUIDs,",")
 r:=result{key:key,driver:d.Service,problem:d.Problem}
 if !strings.EqualFold(d.Service,"WinUSB")||d.Problem==28{
  r.state="driver";if r.driver==""{r.driver="—"};return r
 }
 // No automatic retry of a partial FEL transaction: wait for a new USB session.
 if blocked==key{return result{state:"blocked",key:key,driver:d.Service}}
 t,e:=winusb.Open(d);if e!=nil{r.state="openerror";r.detail=e.Error();return r}
 defer t.Close()
 v,e:=fel.QueryVersion(t)
 if e!=nil{r.state="error";r.detail=e.Error();return r}
 r.ver=v
 if v.Supported(){r.state="ready"}else{r.state="unsupported"}
 return r
}
func rebootTarget(target result)(bool,error){
 if target.state=="adb_verified"&&target.serial!=""{return adbserver.RebootEFEX(target.serial)}
 if !target.nativeADB||target.key==""{return false,fmt.Errorf("no supported ADB target selected")}
 inv,e:=winusb.Scan()
 if e!=nil{return false,e}
 if len(inv.FEL)!=0||len(inv.ADB)!=1||inv.ADB[0].Instance!=target.key{
  return false,fmt.Errorf("the ADB target changed; no reboot was sent")
 }
 d:=inv.ADB[0]
 if d.Problem!=0||!strings.EqualFold(d.Service,"WinUSB")||(d.StatusKnown&&!d.Started){return false,fmt.Errorf("ADB WinUSB is not ready")}
 if current,e:=adbserver.List();e==nil{for _,d:=range current{if d.LocalCandidate(){return false,fmt.Errorf("a local ADB server now owns a device; wait for its authorization or stop it before using direct USB")}}}
 t,e:=winusb.OpenADB(d)
 if e!=nil{return false,fmt.Errorf("ADB USB access failed. Close other ADB tools or authorize the existing ADB server: %w",e)}
 defer t.Close()
 return adbwire.RebootEFEX(t,adbwire.LocalKey)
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
 case r:=<-rebootResults:
  rebootPending=false
  if r.sent{transitionUntil=time.Now().Add(15*time.Second)}
  if r.err!=nil&&!r.sent{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(r.err.Error()))),uintptr(unsafe.Pointer(w(tr("Команда не отправлена","Command not sent")))),0x30)}
  if r.err!=nil&&r.sent{
   note:=tr("Команда отправлена, но подтверждение не получено. Проверяем состояние USB.\r\n","Command sent, but acknowledgment was not received. Checking USB state.\r\n")+r.err.Error()
   msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(note))),uintptr(unsafe.Pointer(w(windowTitle))),0x30)
  }
  if !busy{startScan(false)}
  render()
 default:
 }
 select{
 case r:=<-results:
  busy=false
  if r.generation!=generation{startScan(true);return}
  if r.state=="blocked"&&r.key==last.key{r=last}
  if r.state=="error"{lastError=r.key}else if r.state!="blocked"&&r.key!=lastError{lastError=""}
  last=r
  lastCompleted=time.Now()
  if dirty{dirty=false}
  if advancePending{advancePending=false;if r.state=="ready"{page=2}}
  render()
 default:
 }
 if !busy&&time.Since(lastCompleted)>time.Second{startScan(false)}
}
func openURL(url string){
 if url=="device-manager"{
  shellExec.Call(mainWindow,uintptr(unsafe.Pointer(w("open"))),uintptr(unsafe.Pointer(w("devmgmt.msc"))),0,0,1)
  return
 }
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
  generation++;last=result{};lastError="";page=1;dirty=true;advancePending=false
  render()
  if !busy{startScan(true)}
  return 0
 case wmCommand:
  switch wp&0xffff{
  case idLang:english=!english;render()
  case idLink:
   if activeURL!=""{openURL(activeURL)}
  case idLogo:openURL("https://github.com/Gpt-IdeaForge")
  case idChatLogo:openURL("https://chatgpt.com/")
  case idReboot:
   if activeADB&&!dirty&&!rebootPending{
    target:=last
    targetGeneration:=generation
    answer,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Проверить кубик и перезагрузить его в FEL? При необходимости подтвердите авторизацию ADB на кубике.","Verify the projector and reboot into FEL? Approve ADB authorization on the projector if requested.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
    if answer==6&&targetGeneration==generation&&!dirty{
     rebootPending=true;render()
     go func(){sent,e:=rebootTarget(target);rebootResults<-rebootResult{sent,e}}()
    }
   }
  case idNext:
   if last.state=="ready"&&!dirty&&!advancePending{
    advancePending=true
    if !busy{startScan(false)}
    render()
   }
  case idBack:page=1;render()
  }
  return 0
 case wmDrawItem:
  // Draw inline links with an underline, link color and keyboard focus.
  // LPARAM is a pointer to a Windows-owned DRAWITEMSTRUCT for this message.
  item:=(*drawItem)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
  if item!=nil&&item.CtlID==idLogo{paintBrand(item.HDC,item.Rect,ideaLogo,"IdeaForge",item.ItemState&0x10!=0);return 1}
  if item!=nil&&item.CtlID==idChatLogo{paintBrand(item.HDC,item.Rect,chatLogo,"ChatGPT",item.ItemState&0x10!=0);return 1}
  if item!=nil&&(item.CtlID==idLang||item.CtlID==idLink||item.CtlID==idBack){
   fillRect.Call(item.HDC,uintptr(unsafe.Pointer(&item.Rect)),whiteBrush)
   setBkMode.Call(item.HDC,1)
   setTextColor.Call(item.HDC,rgb(27,88,157))
   old,_,_:=selectObject.Call(item.HDC,linkFont)
   buf:=make([]uint16,768)
   n,_,_:=user.NewProc("GetWindowTextW").Call(item.Hwnd,uintptr(unsafe.Pointer(&buf[0])),uintptr(len(buf)))
   r:=item.Rect;r.Left+=int32(px(1));r.Right-=int32(px(1))
   flags:=uintptr(0x20|0x4|0x800) // SINGLELINE, VCENTER, NOPREFIX
   if item.CtlID==idLang{flags|=1}
   drawText.Call(item.HDC,uintptr(unsafe.Pointer(&buf[0])),n,uintptr(unsafe.Pointer(&r)),flags)
   if item.ItemState&0x10!=0{drawFocus.Call(item.HDC,uintptr(unsafe.Pointer(&item.Rect)))}
   selectObject.Call(item.HDC,old)
   return 1
  }
 case wmSetCursor:
  if wp==controls["lang"]||wp==controls["recommendationLink"]||wp==controls["back"]||wp==controls["ifbrand"]||wp==controls["chatbrand"]{
   setCursor.Call(handCursor);return 1
  }
 case wmCtlColorStatic:
  if lp==controls["rule1"]||lp==controls["rule2"]{return ruleBrush}
  setBkMode.Call(wp,1)
  color:=rgb(30,46,61)
  if lp==controls["status"]{
   if last.state=="ready"&&!dirty{color=rgb(0,119,89)}else if last.state=="error"||last.state=="openerror"||last.state=="driver"||last.state=="unsupported"||last.state=="unknown"||last.state=="adb_driver"||last.state=="adb_auth"||last.state=="adb_offline"||last.state=="adb_multiple"{color=rgb(161,82,0)}else{color=rgb(37,95,148)}
  }
  if lp==controls["version"]{color=rgb(88,105,120)}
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
 loadLogo()
 ruleBrush,_,_=createBrush.Call(rgb(222,229,236))
 font=makeFont(17,400,0);smallFont=makeFont(14,400,0);titleFont=makeFont(20,600,0);statusFont=makeFont(23,600,0)
 linkFont=makeFont(16,400,1);brandFont=makeFont(17,600,0)
 handCursor,_,_=loadCursor.Call(0,32649)
 cursor,_,_:=loadCursor.Call(0,32512)
 icon,_,_:=loadIcon.Call(0,32512)
 name:=w("IdeaForgeCinemoodFEL")
 wc:=windowClass{Style:3,Proc:syscall.NewCallback(wndProc),Instance:instance,Cursor:cursor,Icon:icon,IconSmall:icon,Brush:whiteBrush,ClassName:name}
 wc.Size=uint32(unsafe.Sizeof(wc))
 r,_,_:=reg.Call(uintptr(unsafe.Pointer(&wc)))
 if r==0{msgBox.Call(0,uintptr(unsafe.Pointer(w("Cannot register window"))),uintptr(unsafe.Pointer(w(windowTitle))),16);return}
 const style=0x00CA0000 // caption, system menu, minimize box; fixed logical layout
 bounds:=rectangle{Right:int32(px(814)),Bottom:int32(px(546))}
 rect.Call(uintptr(unsafe.Pointer(&bounds)),style,0,0)
 mainWindow,_,_=create.Call(0,uintptr(unsafe.Pointer(name)),uintptr(unsafe.Pointer(w(windowTitle))),style,0x80000000,0x80000000,uintptr(bounds.Right-bounds.Left),uintptr(bounds.Bottom-bounds.Top),0,0,instance,0)
 if mainWindow==0{msgBox.Call(0,uintptr(unsafe.Pointer(w("Cannot create window"))),uintptr(unsafe.Pointer(w(windowTitle))),16);return}
 initUI()
 show.Call(mainWindow,5)
 var msg message
 for{r,_,_:=getMessage.Call(uintptr(unsafe.Pointer(&msg)),0,0,0);if int32(r)<=0{break};translate.Call(uintptr(unsafe.Pointer(&msg)));dispatch.Call(uintptr(unsafe.Pointer(&msg)))}
 for _,f:=range []uintptr{font,smallFont,titleFont,statusFont,brandFont,linkFont,whiteBrush,ruleBrush}{if f!=0{deleteObject.Call(f)}}
}
