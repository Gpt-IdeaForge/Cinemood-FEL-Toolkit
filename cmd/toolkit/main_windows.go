package main

import (
 "fmt"
 "os"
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
 wmDestroy=2;wmClose=0x10;wmCommand=0x111;wmTimer=0x113;wmDeviceChange=0x219;wmSetFont=0x30;wmCtlColorEdit=0x133;wmCtlColorStatic=0x138;wmDrawItem=0x2b;wmSetCursor=0x20
 idLang=101;idLink=102;idNext=105;idBack=106;idLogo=107;idChatLogo=108;idReboot=109;idMonitor=110;idPowerOff=111;idRestart=112;idSD=113;idRunSD=114;idUSBTest=115;idRunUSBTest=116;idRAMFill=117;idRAMSize=118;idBulk=120;idRunBulk=121;idBulkExit=123;idRAMRO=124;idRAMRadio=125;idSDRadio=126;idMSCExit=127;idLEDInfo=128;idLEDEnable=129;idLEDDotBase=140
)
var(
 user=syscall.NewLazyDLL("user32.dll")
 kernel=syscall.NewLazyDLL("kernel32.dll")
 gdi=syscall.NewLazyDLL("gdi32.dll")
 shell=syscall.NewLazyDLL("shell32.dll")
 create=user.NewProc("CreateWindowExW")
 destroyWindow=user.NewProc("DestroyWindow")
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
 createPen=gdi.NewProc("CreatePen")
 ellipse=gdi.NewProc("Ellipse")
 deleteObject=gdi.NewProc("DeleteObject")
 setBkMode=gdi.NewProc("SetBkMode")
 setBkColor=gdi.NewProc("SetBkColor")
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
type adbTarget struct{ serial,key,description,port string }
type result struct{ generation uint64; state connectionState; detail,driver,key,port,hardware string; ver fel.Version; problem uint32; targets []adbTarget }
type rebootResult struct{ sent bool; err error }
func w(s string)*uint16{p,_:=syscall.UTF16PtrFromString(s);return p}
func tr(ru,en string)string{if english{return en};return ru}
func px(n int)int{return n*scale/96}
func rgb(r,g,b uintptr)uintptr{return r|g<<8|b<<16}
func label(name string,x,y,ww,hh int,fontHandle uintptr){
 add(name,"STATIC",0x80,0,x,y,ww,hh,fontHandle) // SS_NOPREFIX: show literal ampersands in USB IDs
}
func button(name string,id,x,y,ww,hh int){
 add(name,"BUTTON",0x00010000|0x00000000,id,x,y,ww,hh,font)
}
// A keyboard-accessible native control rendered as an inline text link, not a command button.
func link(name string,id,x,y,ww,hh int){
 add(name,"BUTTON",0x00010000|0x0000000b,id,x,y,ww,hh,linkFont)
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
type ledLegendEntry struct{ru,en string; color uintptr}
var ledLegend=[]ledLegendEntry{
 {"Синий — SD-карта","Blue — SD card",rgb(37,99,235)},
 {"Белый — RAM-диск","White — RAM disk",rgb(255,255,255)},
 {"Красный — запись и сброс кэша","Red — writing and flushing",rgb(220,38,38)},
 {"Зелёный — чтение","Green — reading",rgb(22,144,65)},
 {"Пурпурный — кабель отключён","Purple — cable disconnected",rgb(170,38,190)},
 {"Жёлтый — критическая ошибка","Yellow — critical error",rgb(255,213,0)},
}
func ledLegendName(i int,dot bool)string{
 if dot{return fmt.Sprintf("leddot%d",i)}
 return fmt.Sprintf("ledlabel%d",i)
}
func initUI(){
 // Create controls without hard-coded coordinates. layoutUI assigns their
 // final positions from the actual client area and the current dialog font.
 label("status",0,0,1,1,statusFont)
 link("lang",idLang,0,0,1,1)
 label("detail",0,0,1,1,font)
 add("detailScroll","EDIT",0x00a10844,0,0,0,1,1,font)
 label("rule1",0,0,1,1,font)
 label("instructions",0,0,1,1,titleFont)
 link("recommendationLink",idLink,0,0,1,1)
 button("reboot",idReboot,0,0,1,1)
 button("monitor",idMonitor,0,0,1,1)
 button("poweroff",idPowerOff,0,0,1,1)
 button("restart",idRestart,0,0,1,1)
 button("sd",idSD,0,0,1,1)
 button("runsd",idRunSD,0,0,1,1)
 button("usbtest",idUSBTest,0,0,1,1)
 button("runusbtest",idRunUSBTest,0,0,1,1)
 button("mscexit",idMSCExit,0,0,1,1)
 button("bulk",idBulk,0,0,1,1)
 button("ledinfo",idLEDInfo,0,0,1,1)
 add("ledenable","BUTTON",0x00010003,idLEDEnable,0,0,1,1,font)
 for i:=range ledLegend{
  add(ledLegendName(i,true),"STATIC",0x0d,idLEDDotBase+i,0,0,1,1,font)
  // SS_OWNERDRAW: exact centered shape independent of font glyph metrics.
  label(ledLegendName(i,false),0,0,1,1,font)
 }
 button("runbulk",idRunBulk,0,0,1,1)
 button("bulkexit",idBulkExit,0,0,1,1)
 add("bulklog","EDIT",0x00a10844,0,0,0,1,1,font)
 add("ramro","BUTTON",0x00010003,idRAMRO,0,0,1,1,font)
 add("ramradio","BUTTON",0x00010004,idRAMRadio,0,0,1,1,font)
 add("sdradio","BUTTON",0x00010004,idSDRadio,0,0,1,1,font)
 add("ramfill","BUTTON",0x00010003,idRAMFill,0,0,1,1,font)
 label("ramlabel",0,0,1,1,font)
 add("ramsize","COMBOBOX",0x00210003,idRAMSize,0,0,1,100,font)
 sizes:=fel.RAMSizes();for _,size:=range sizes{send.Call(controls["ramsize"],0x143,0,uintptr(unsafe.Pointer(w(fmt.Sprintf("%d MiB",size)))))}
 send.Call(controls["ramsize"],0x14e,uintptr(len(sizes)-1),0)
 send.Call(controls["ramradio"],0xf1,1,0);send.Call(controls["ramro"],0xf1,1,0)
 label("body",0,0,1,1,font)
 add("bodyScroll","EDIT",0x00a10844,0,0,0,1,1,font)
 add("powerlog","EDIT",0x00a10844,0,0,0,1,1,font)
 add("sdlog","EDIT",0x00a10844,0,0,0,1,1,font)
 add("usbtestlog","EDIT",0x00a10844,0,0,0,1,1,font)
 button("next",idNext,0,0,1,1)
 link("back",idBack,0,0,1,1)
 label("rule2",0,0,1,1,font)
 add("ifbrand","BUTTON",0x0001000b,idLogo,0,0,1,1,brandFont)
 add("chatbrand","BUTTON",0x0001000b,idChatLogo,0,0,1,1,brandFont)
 label("version",0,0,1,1,font)
 uiReady=true
 render()
 startScan(false)
 setTimer.Call(mainWindow,1,500,0)
}

type connectionView struct { status,detail,heading,body,linkText,linkURL string; adbAction,adbEnabled bool }
func viewFor(r result) connectionView {
 var v connectionView
 switch r.state {
 case "bulk_ready","bulk_driver","bulk_wait":
  return bulkView(r)
 case "msc_parent","msc_parent_timeout":
  v.status=tr("○  USBSTOR найден · ожидаем диск","○  USBSTOR found · waiting for disk")
  v.detail=r.detail;v.heading="USB Mass Storage"
  v.body=tr("Windows запустила USBSTOR, но физический дисковый интерфейс ещё не подтверждён. Буква тома не требуется. Дождитесь обнаружения диска; не инициализируйте его.","Windows started USBSTOR but the physical disk interface is not confirmed. A volume letter is not required. Wait for the disk; do not initialize it.")
  if r.state==stateMSCParentTimeout{v.status=tr("○  Диск не подтверждён за 30 с","○  Disk not confirmed within 30 s");v.body=tr("USBSTOR запущен, но Windows не создала подтверждённый дисковый интерфейс. Не форматируйте диск. Можно безопасно извлечь устройство и проверить FEL.","USBSTOR started but Windows did not confirm a disk interface. Do not format the disk. You can safely eject and check FEL.")}
 case "msc_driver_timeout":
  v.status=tr("○  Драйвер USB-диска не готов за 30 с","○  USB disk driver not ready within 30 s")
  v.detail=r.detail;v.heading="USB Mass Storage"
  v.body=tr("Windows обнаружила USB-устройство, но рабочий USBSTOR не подтверждён. Если диск безопасно извлечён, удерживайте кнопку «Вправо» на кубике в течение 3 секунд.","Windows detected a USB device, but an active USBSTOR driver was not confirmed. If the disk is safely removed, hold the Right button on the projector for 3 seconds.")
 case "usbtest":
  v.status=tr("●  USB-диск обнаружен Windows","●  Windows disk interface detected")
  v.detail=r.detail;v.heading="USB Mass Storage"
  v.body=tr("Обычное извлечение Windows сохраняет режим USB-диска и данные RAM при питании: можно подключить к другому ПК. Кнопка Toolkit возвращает в FEL (нужны права администратора); данные RAM теряются. Или после безопасного извлечения удерживайте кнопку «Вправо» на кубике в течение 3 секунд.","Normal Windows safe removal retains USB disk mode and RAM data while powered, ready for another PC. Toolkit eject returns to FEL (administrator rights required) and loses RAM data. Or after safe removal hold the Right button on the projector for 3 seconds.")
 case "usbtest_ejected":
  v.status=tr("○  USB-диск извлечён","○  USB disk ejected")
  v.detail=r.detail;v.heading="USB Mass Storage"
  v.body=tr("Windows завершила работу с диском. Mass Storage сохраняется. Можно переподключить USB к другому ПК; для FEL удерживайте кнопку «Вправо» на кубике в течение 3 секунд.","Windows removed the disk. MSC is retained. Reconnect USB to another PC; hold the Right button on the projector for 3 seconds to return to FEL.")
 case "usbtest_lost":
  v.status=tr("○  USB-диск больше не обнаружен","○  USB disk no longer detected")
  v.heading="USB Mass Storage"
  v.body=tr("При отключении USB кубик остаётся в режиме USB-диска, пока есть питание. Подключите кабель снова или для возврата в FEL удерживайте кнопку «Вправо» на кубике в течение 3 секунд.","With power maintained, unplugging USB retains disk mode. Reconnect or hold the Right button on the projector for 3 seconds to return to FEL.")
 case "usbtest_wait":
  v.status=tr("○  Ожидаем USB","○  Waiting for USB")
  v.detail=r.detail;v.heading=tr("Переключение интерфейса","Switching interface")
  v.body=tr("Ожидаем обнаружения Windows.","Waiting for Windows detection.")
  if r.detail!=""{v.status=tr("○  USB-диск обнаружен, не активен","○  USB disk detected, inactive");v.heading=tr("Возврат в FEL","Return to FEL");v.body=tr("Если диск извлечён, удерживайте кнопку «Вправо» на кубике в течение 3 секунд или переподключите кабель. Статус обновится автоматически.","If the disk has been ejected, hold the Right button on the projector for 3 seconds or reconnect the cable. The status updates automatically.")}
 case "ready":
  v.status=tr("●  FEL с драйвером · Allwinner A33","●  FEL with driver · Allwinner A33")
  v.detail=fmt.Sprintf("USB 1F3A:EFE8  |  WinUSB  |  SoC 0x%04X  |  FEL %d\r\nScratchpad: 0x%08X",r.ver.SoC,r.ver.Protocol,r.ver.Scratchpad)
  v.heading=tr("Устройство готово","Device ready")
  v.body=tr("Соединение подтверждено ответом BootROM. Наличие SD-карты не требуется.\r\nРекомендуемый заряд аккумулятора — не менее 30%. Не работайте при низком заряде. Вход в FEL проверен при нормальном заряде и полном разряде; перед операциями зарядите кубик.\r\nНажмите «Далее», чтобы перейти к операциям.","The BootROM response confirms the connection. An SD card is not required.\r\nRecommended battery charge: at least 30%. Avoid using Toolkit with a low battery. FEL entry has been verified with a normal charge and a fully discharged battery; charge the projector before operations.\r\nClick Next to continue to operations.")
 case "driver":
  v.status=tr("●  FEL без драйвера WinUSB","●  FEL without WinUSB driver")
  v.detail=tr("USB 1F3A:EFE8  |  Драйвер: ","USB 1F3A:EFE8  |  Driver: ")+r.driver
  if r.problem!=0{v.detail+=fmt.Sprintf("  |  Windows: %d",r.problem)}
  v.heading=tr("Установите драйвер WinUSB","Install the WinUSB driver")
  v.linkText=tr("Скачать Zadig с официального сайта  ↗","Download Zadig from the official website  ↗")
  v.linkURL="https://zadig.akeo.ie/"
  v.body=tr("1. Запустите Zadig и включите Options → List All Devices.\r\n2. Выберите ТОЛЬКО устройство с USB ID 1F3A:EFE8.\r\n3. Выберите WinUSB и нажмите Install Driver / Replace Driver.\r\n4. Закройте Zadig; при необходимости переподключите USB.\r\nСтатус обновится автоматически.","1. Open Zadig and select Options → List All Devices.\r\n2. Select ONLY the device with USB ID 1F3A:EFE8.\r\n3. Select WinUSB and click Install Driver / Replace Driver.\r\n4. Close Zadig; reconnect USB if needed.\r\nThe status updates automatically.")
 case "blocked":
  v.status=tr("●  FEL заблокирован после ошибки","●  FEL blocked after error")
  v.detail=r.detail;v.heading=tr("Требуется холодный перезапуск","Cold restart required")
  v.body=tr("Прежняя операция не подтверждена. Не отправляем команды в FEL. После завершения всех операций с диском отключите USB, полностью выключите кубик и снова войдите в FEL. Затем подтвердите холодный перезапуск.","The previous operation was not confirmed. No FEL commands are sent. After all disk operations finish, unplug USB, fully power off the projector and enter FEL again. Then confirm the cold restart.")
  v.linkText=tr("Подтвердить холодный перезапуск","Confirm cold restart");v.linkURL="confirm-recovery"
  if adbRecovery.until.After(time.Now()){
   v.heading=tr("Подтвердите возврат из Android","Confirm return from Android")
   v.body=tr("Обнаружен FEL, но USB-порт не удалось однозначно сопоставить с ADB. Подтвердите, что это тот же кубик, перезагруженный из Android.","FEL is detected, but its USB port could not be matched to ADB. Confirm this is the same projector rebooted from Android.")
   v.linkText=tr("Подтвердить устройство","Confirm device")
  }
 case "handoff_timeout","session_mismatch":
  v.status=tr("○  Переход USB не подтверждён","○  USB transition unconfirmed")
  v.detail=r.detail;v.heading=tr("Восстановление соединения","Recover connection")
  v.body=tr("Ожидаемый интерфейс или физический USB-порт не подтверждён. Другому устройству команды не отправляются. Если диск уже безопасно извлечён, удерживайте кнопку «Вправо» на кубике в течение 3 секунд. При необходимости выполните холодный перезапуск и снова войдите в FEL.","The expected interface or physical USB port was not confirmed. No commands are sent to another device. If the disk is safely removed, hold the Right button on the projector for 3 seconds. If necessary, cold restart and re-enter FEL.")
  if strings.HasPrefix(r.key,"USB\\VID_1F3A&PID_EFE8"){v.linkText=tr("Подтвердить холодный перезапуск","Confirm cold restart");v.linkURL="confirm-recovery"}
 case "openerror","error":
  v.status=tr("●  FEL с драйвером · нет ответа","●  FEL with driver · no response")
  v.detail="USB 1F3A:EFE8  |  WinUSB\r\n"+r.detail
  v.heading=tr("Проверьте USB-подключение","Check the USB connection")
  v.linkText=tr("Инструкция по установке WinUSB  ↗","WinUSB installation guide  ↗")
  v.linkURL=guide+"/blob/main/README.md"
  if english{v.linkURL=guide+"/blob/main/README.en.md"}
  v.body=tr("Закройте sunxi-fel и другие утилиты FEL.\r\nПроверьте WinUSB, кабель и USB-порт.\r\nНе заменяйте драйверы других устройств.","Close sunxi-fel and any other FEL utilities.\r\nCheck WinUSB, cable and USB port.\r\nDo not replace drivers for unrelated devices.")
  if r.state=="error"{
   v.body+=tr("\r\nПереподключите кубик после полного выключения. Подтвердите холодный перезапуск перед продолжением.","\r\nReconnect the projector after fully powering off. Confirm the cold restart before continuing.")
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
 case "adb_server","adb","adb_auth","adb_offline","adb_multiple","adb_driver":
  v.status=tr("●  ADB подключён","●  ADB connected")
  v.detail=r.detail
  if r.state=="adb_auth"{v.status=tr("●  ADB · требуется авторизация","●  ADB · authorization required")}
  if r.state=="adb_offline"{v.status=tr("●  ADB · устройство offline","●  ADB · device offline")}
  if r.state=="adb_multiple"{v.status=tr("●  Подключено несколько устройств ADB","●  Multiple ADB devices connected")}
  if r.state=="adb_driver"{v.status=tr("●  ADB без рабочего драйвера","●  ADB without a working driver")}
  v.heading=tr("Переведите кубик в FEL","Switch the projector to FEL")
  // The button is available for every detected ADB state. Authorization,
  // driver access and remote service errors are handled by the actual command.
  v.adbAction=true;v.adbEnabled=true
  v.body=tr("Нажмите кнопку. Программа отправит команду перезагрузки в FEL\r\nи автоматически обнаружит новый режим.\r\nЕсли Android запросит разрешение на отладку по USB, подтвердите его.","Click the button. The application will send the FEL reboot command\r\nand automatically detect the new mode.\r\nIf Android requests USB debugging authorization, approve it.")
  switch r.state{
  case "adb_auth":
   v.body=tr("Подтвердите авторизацию отладки по USB на кубике, если появится запрос.\r\nНажмите кнопку для перезагрузки в FEL.","Approve USB debugging authorization on the projector if requested.\r\nClick the button to reboot into FEL.")
  case "adb_offline":
   v.body=tr("ADB не отвечает. При необходимости переподключите USB.\r\nНажмите кнопку для попытки перезагрузки в FEL.","ADB is not responding. Reconnect USB if needed.\r\nClick the button to attempt a reboot into FEL.")
  case "adb_multiple":
   v.body=tr("Нажмите кнопку и выберите нужное устройство.\r\nКоманда будет отправлена только выбранному устройству.","Click the button and select the intended device.\r\nThe command is sent only to the selected device.")
  case "adb_driver":
   v.linkText=tr("Руководство по USB-драйверам Android","Android USB driver guide")
   v.linkURL="https://developer.android.com/studio/run/oem-usb"
   v.body=tr("Это интерфейс ADB, не FEL. Для перезагрузки нужен доступ к ADB.\r\nЕсли попытка завершится ошибкой, установите подходящий драйвер\r\nили войдите в FEL кнопками. Не заменяйте драйвер ADB драйвером FEL.","This is an ADB interface, not FEL. Reboot requires ADB access.\r\nIf the attempt fails, install the appropriate driver or use the\r\nphysical buttons. Do not replace the ADB driver with the FEL driver.")
  }
 case "adb_connecting":
  v.status=tr("○  Отправляем команду ADB…","○  Sending ADB command…")
  v.heading=tr("При необходимости подтвердите доступ","Approve access if requested")
  v.body=tr("Если кубик запросит авторизацию отладки по USB, подтвердите её.\r\nНе отсоединяйте USB во время перезагрузки.","If the projector requests USB debugging authorization, approve it.\r\nDo not unplug USB during reboot.")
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
  v.body=tr("1. Выключите кубик штатно. Если не помогает, удерживайте Power не менее 30 с для аппаратного выключения (по возможности после завершения записи). Отсоедините USB и зажмите «Вправо».\r\n2. Удерживая кнопку, подключите USB к ПК. При разряженной батарее подождите 0,5–1 с.\r\n3. Нажмите Power один раз, затем ещё трижды коротко.\r\n4. Подождите и отпустите «Вправо».\r\nБез SD-карты FEL может активироваться сразу при подключении USB.","1. Shut down normally. If this fails, hold Power for at least 30 s to force a hardware shutdown (after writes finish, if possible). Unplug USB and hold Right.\r\n2. Keep holding Right and connect USB to the PC. If the battery is discharged, wait 0.5–1 s.\r\n3. Press Power once, then three more brief presses.\r\n4. Wait and release Right.\r\nWithout an SD card, connecting USB may enter FEL immediately.")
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
func recoveryDiscoveryView(v connectionView,r result,blocked bool,reason string)connectionView{
 if !blocked||(!strings.HasPrefix(string(r.state),"adb")&&r.state!="none"&&r.state!="unknown"){return v}
 if strings.HasPrefix(string(r.state),"adb")&&v.adbAction{
  v.heading=tr("Переведите кубик в FEL","Switch the projector to FEL")
  if reason!=""{v.detail+="\r\n"+tr("Незавершённая операция: ","Unconfirmed operation: ")+reason}
  v.body+=tr("\r\nЕсть незавершённая операция. Перезагрузка из ADB доступна после подтверждения; Toolkit проверит возврат в FEL.","\r\nAn earlier operation is unconfirmed. ADB reboot is available after confirmation; Toolkit will verify FEL.")
  return v
 }
 v.adbEnabled=false
 v.heading=tr("Требуется холодный перезапуск","Cold restart required")
 if reason!=""{v.detail+="\r\n"+tr("Незавершённая операция: ","Unconfirmed operation: ")+reason}
 v.body=tr("Обнаружение USB и ADB остаётся доступным. Команды заблокированы до подтверждения холодного перезапуска. Завершите операции, полностью выключите кубик, войдите в FEL кнопками и подтвердите перезапуск в Toolkit.","USB and ADB discovery remain available. Commands are blocked until a cold restart is confirmed. Finish operations, fully power off the projector, use the buttons to enter FEL, then confirm the restart in Toolkit.")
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
 ready:=r.state==stateReady&&!dirty&&!recoveryBlocked&&!usbFlow.active()&&!mscEjectWaiting
 if page==2&&!ready&&!dirty&&!operationActive(){page=1}
 visible("back",page>1);visible("next",page==1)
 visible("ledinfo",page==2);enabled("ledinfo",!operationActive());text("ledinfo",tr("Индикация LED","LED indicators"))
 visible("ledenable",page==7);enabled("ledenable",!operationActive());text("ledenable",tr("Светодиодная индикация (при следующем подключении USB-диска)","LED indication (next USB disk connection)"));send.Call(controls["ledenable"],0xf1,boolCheck(usbLED),0)
 for i,e:=range ledLegend{
  dot,name:=ledLegendName(i,true),ledLegendName(i,false)
  visible(dot,page==7);visible(name,page==7)
  if page==7{text(name,tr(e.ru,e.en))}
 }
 enabled("back",!operationActive()&&!mscEjectWaiting)
 for _,name:=range []string{"poweroff","restart","sd","usbtest"}{visible(name,page==2)}
 visible("monitor",page==2||page==3);visible("runsd",page==4)
 visible("runusbtest",page==5);visible("mscexit",page==5||page==1&&(r.state==stateMSC||r.state==stateMSCParent||r.state==stateMSCParentTimeout||mscEjectActive||mscEjectWaiting));text("mscexit",tr("Извлечь и вернуться в FEL","Eject and return to FEL"));if mscEjectActive||mscEjectWaiting{text("mscexit",tr("Завершаем…","Finishing…"))};enabled("mscexit",(page==1||page==5)&&!dirty&&!operationActive()&&!mscEjectWaiting&&mscEjectAllowed(r,usbTestSerial));text("usbtest","USB Mass Storage");text("runusbtest",tr("Подключить диск","Connect disk"))
 enabled("usbtest",ready&&!operationActive());enabled("runusbtest",ready&&!operationActive()&&!mscEjectWaiting&&!usbTestSession)
 text("monitor",tr("Мониторинг питания","Power monitoring"))
 if page==3{text("monitor",tr("Начать мониторинг","Start monitoring"))};if powerKind=="monitor"{text("monitor",tr("Остановить мониторинг","Stop monitoring"))}
 text("sd",tr("Диагностика SD-карты","SD card diagnostics"))
 text("runsd",tr("Начать проверку","Start test"));if sdLast!=nil{text("runsd",tr("Повторить проверку","Repeat test"))}
 if sdActive{text("runsd",tr("Проверяем…","Testing…"))}
 enabled("sd",ready&&!operationActive());enabled("runsd",ready&&!operationActive())
 text("poweroff",tr("Выключение","Power off"))
 text("restart",tr("Перезагрузка","Restart"))
 enabled("monitor",(page==2||page==3)&&((ready&&!operationActive())||(powerKind=="monitor"&&!powerStopping)))
 enabled("poweroff",page==2&&ready&&!operationActive())
 enabled("restart",page==2&&ready&&!operationActive())
 // Do not flicker the button during ordinary USB polling. Clicking it always
 // requests a fresh successful VERSION response before entering page 2.
 enabled("next",ready&&!operationActive()&&!advancePending)
 if dirty&&(busy||operationActive()){r=result{}}
 if r.state==stateReady&&recoveryBlocked{r.state=stateBlocked;r.detail=recoveryReason}
 if rebootPending{r=result{state:"adb_connecting"}}else if time.Now().Before(transitionUntil)&&(r.state==""||r.state=="none"||strings.HasPrefix(string(r.state),"adb")){r=result{state:"transition"}}
 v:=viewFor(r)
 if page==1&&(mscEjectActive||mscEjectWaiting||(mscEjectNotice!=""&&(r.state=="usbtest"||r.state==stateMSCParent||r.state==stateMSCParentTimeout||r.state=="usbtest_ejected"||r.state=="usbtest_lost"||r.state=="usbtest_wait"||r.state=="none"))){v.body=mscEjectBody()}
 if page>1&&r.state!=stateBlocked&&r.state!=stateHandoffTimeout&&r.state!=stateMismatch{
  switch page{
  case 2:
   v.heading=tr("Операции","Operations")
   v.body=tr("Выберите инструмент. Операции выполняются через FEL.","Choose a tool. Operations use FEL.")
   if powerKind!=""{v.body=powerBody()}
  case 3:
   v.heading=tr("Мониторинг питания","Power monitoring");v.body=powerBody()
  case 4:
   v.heading=tr("Диагностика SD-карты","SD card diagnostics");v.body=sdBody()
  case 5:
   v.heading="USB Mass Storage";if r.state!=stateMSCParent&&r.state!=stateMSCParentTimeout&&r.state!=stateMSCDriverTimeout{v.body=usbTestBody()}
  case 6:
   v.heading="USB Bulk Benchmark";v.body=bulkBody()
  case 7:
   v.heading=tr("Индикация LED","LED indicators")
   v.body=tr("Красный и зелёный горят во время операции и могут естественно мерцать. При отключении кабеля режим USB-диска сохраняется, пока есть питание. В FEL или при снятой галочке индикатор выключен.","Red and green remain on during activity and may naturally flicker. Unplugging retains USB disk mode while powered. The indicator is off in FEL or when unchecked.")
  }
  if (page!=6||r.state!="bulk_driver")&&v.linkURL!="confirm-recovery"{v.linkText="";v.linkURL=""};v.adbAction=false
 }
 if page==1{v=recoveryDiscoveryView(v,r,recoveryBlocked,recoveryReason)}
 if page==1&&v.linkURL==""&&len(usbTestLines)>0&&!operationActive()&&!mscEjectWaiting{
  v.linkText=tr("Последний журнал Mass Storage","Last Mass Storage log");v.linkURL="show-msc-log"
 }
 if advancePending{
  v.heading=tr("Проверяем соединение перед переходом…","Verifying the connection before continuing…")
 }
 text("status",v.status);text("detail",v.detail)
 text("instructions",v.heading);text("body",v.body)
 activeURL=v.linkURL
 activeADB=v.adbAction&&v.adbEnabled&&!operationActive()&&!dirty&&!mscEjectWaiting&&(!usbFlow.active()||recoveryBlocked)
 text("recommendationLink",v.linkText)
 visible("recommendationLink",v.linkURL!="")
 visible("reboot",v.adbAction);enabled("reboot",activeADB)
 showLog:=page==3
 visible("powerlog",showLog)
 if showLog{
  log:=formatPowerLog()
  if log!=lastPowerLog{
   text("powerlog",log);lastPowerLog=log
   end:=uintptr(len(syscall.StringToUTF16(log))-1)
   send.Call(controls["powerlog"],0xb1,end,end) // EM_SETSEL
   send.Call(controls["powerlog"],0xb7,0,0) // EM_SCROLLCARET
  }
 }
 visible("sdlog",page==4)
 if page==4{
  log:=formatSDLog()
  if log!=lastSDLog||sdLast==nil{text("sdlog",log);lastSDLog=log}
 }
 renderedView=v
 renderUSBTest()
 renderBulk()
 renderedLog=showLog||page==4||page==5||page==6
 layoutUI()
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
// Use every transport reported by ADB, without product, model, serial-pattern
// or vendor restrictions. Prefer the already-running server over direct USB.
func adbConnection(usb []winusb.Device,server []adbserver.Device)result{
 r:=result{detail:deviceDetail(usb)}
 if len(server)>0{
  r.state="adb_server"
  for _,d:=range server{
   desc:=d.Serial
   if d.Model!=""{desc+=" | "+d.Model}
   desc+=" | "+d.State
   // A composite USB interface may not expose its device serial in the
   // instance suffix. A single physical USB ADB + single local transport
   // can be paired for recovery; network/emulator targets cannot.
   port:=""
   if !strings.Contains(d.Serial,":")&&!strings.HasPrefix(d.Serial,"emulator-"){
    if len(usb)==1&&len(server)==1{port=adbPhysicalPort(usb[0].Location)}
   }
   r.targets=append(r.targets,adbTarget{serial:d.Serial,description:desc,port:port})
  }
  if r.detail!=""{r.detail+="\r\n"}
  r.detail+="ADB: "+r.targets[0].description
  if len(server)>1{r.state="adb_multiple";r.detail+=fmt.Sprintf(" (+%d)",len(server)-1)}else{
   switch server[0].State{case "unauthorized":r.state="adb_auth";case "offline":r.state="adb_offline"}
  }
  return r
 }
 if len(usb)==0{return result{}}
 r.state="adb"
 for _,d:=range usb{
  desc:=deviceDetail([]winusb.Device{d})+"\r\n"+d.Instance
  r.targets=append(r.targets,adbTarget{key:d.Instance,description:desc,port:adbPhysicalPort(d.Location)})
 }
 if len(usb)>1{r.state="adb_multiple"}else{
  d:=usb[0]
  if d.Problem!=0||d.Service==""||(d.StatusKnown&&!d.Started){r.state="adb_driver"}
 }
 return r
}
// A live MSC identity is independent of the GUI's launch serial. Never use
// stale USB nodes or permit FEL commands when more than one target is present.
func mscConnection(inv winusb.Inventory)result{
 if len(inv.USBTest)==0||!winusb.ConflictingMSC(inv){return result{}}
 if len(inv.USBTest)>1||len(inv.FEL)>0{return result{state:"multiple",detail:"FEL / MSC: multiple devices"}}
 d:=inv.USBTest[0]
 if winusb.USBTestSerial(d.Instance)==""{return result{}}
 state:=stateMSC
 if winusb.ConfirmedEjectedMSC(d){state=stateMSCEjected}else if !d.StatusKnown||d.Problem!=0||!d.Started||!strings.EqualFold(d.Service,"USBSTOR"){state=stateMSCWait}else if !d.DiskPresent{state=stateMSCParent}
 return result{state:state,key:d.Instance,port:d.Location,hardware:d.HardwareID,detail:deviceDetail([]winusb.Device{d}),driver:d.Service,problem:d.Problem}
}
// Recovery protects FEL transactions; it must not conceal devices that can
// be discovered without touching the target or sending a reboot command.
func nonFELConnection(gate scanGate,inv winusb.Inventory,server []adbserver.Device)result{
 if r:=adbConnection(inv.ADB,server);r.state!=""{return r}
 if gate.flow.active(){return result{state:gate.flow.waiting(time.Now())}}
 if len(inv.Unknown)>0{return result{state:"unknown",detail:deviceDetail(inv.Unknown)}}
 return result{state:"none"}
}
func scan(gate scanGate)result{
 inv,e:=winusb.Scan()
 if e!=nil{return result{state:"scanerror",detail:e.Error()}}
 if r:=bulkConnection(inv);r.state!=""{return gate.gadget(r)}
 if r:=mscConnection(inv);r.state!=""{return gate.gadget(r)}
 if len(inv.FEL)>1{return result{state:"multiple"}}
 if len(inv.FEL)==0{
  if gate.flow.active()&&!gate.blocked{return result{state:gate.flow.waiting(time.Now())}}
  // A persistent recovery marker blocks commands, not read-only discovery.
  server,_:=adbserver.List()
  return nonFELConnection(gate,inv,server)
 }
 d:=inv.FEL[0]
 key:=felKey(d)
 r:=result{key:key,port:d.Location,driver:d.Service,problem:d.Problem}
 if !strings.EqualFold(d.Service,"WinUSB")||d.Problem==28{
  r.state="driver";if r.driver==""{r.driver="—"};return r
 }
 // Never send VERSION to an unresolved or different FEL attachment.
 if state:=gate.felState(key,d.Location,time.Now());state!=stateReady{r.state=state;return r}
 if _,e:=winusb.SelectFEL(inv,key);e!=nil{r.state="openerror";r.detail=e.Error();return r}
 t,e:=winusb.OpenExclusive(d);if e!=nil{r.state="openerror";r.detail=e.Error();return r}
 defer t.Close()
 v,e:=fel.QueryVersion(t)
 if e!=nil{r.state="error";r.detail=e.Error();return r}
 r.ver=v
 if v.Supported()&&v.Scratchpad==0x7e00{r.state="ready"}else{r.state="unsupported"}
 return r
}
func rebootTarget(target adbTarget)(bool,error){
 if target.serial!=""{return adbserver.RebootEFEX(target.serial)}
 if target.key==""{return false,fmt.Errorf("no ADB device selected")}
 inv,e:=winusb.Scan()
 if e!=nil{return false,e}
 for _,d:=range inv.ADB{
  if d.Instance!=target.key{continue}
  t,e:=winusb.OpenADB(d)
  if e!=nil{return false,fmt.Errorf("ADB USB access failed: %w",e)}
  defer t.Close()
  return adbwire.RebootEFEX(t,adbwire.LocalKey)
 }
 return false,fmt.Errorf("the selected ADB device is no longer connected")
}
// Multiple transports are presented individually. Yes selects the displayed
// device; No advances to the next one; Cancel sends no command.
func selectADBTarget(targets []adbTarget)(adbTarget,bool){
 for i,target:=range targets{
  prompt:=tr("Перезагрузить это устройство в FEL?","Reboot this device into FEL?")+"\r\n\r\n"+target.description
  if recoveryBlocked{prompt+=tr("\r\n\r\nПредыдущая FEL-операция не подтверждена. Завершите работу с дисками. Продолжить перезагрузку из Android?","\r\n\r\nAn earlier FEL operation is unconfirmed. Finish all disk activity. Continue reboot from Android?")}
  flags:=uintptr(0x124) // Yes / No, confirmation
  if len(targets)>1{
   flags=0x123 // Yes / No / Cancel, confirmation
   prompt=fmt.Sprintf("%d / %d\r\n",i+1,len(targets))+prompt+tr("\r\n\r\nДа — перезагрузить; Нет — следующее; Отмена — выход.","\r\n\r\nYes — reboot; No — next device; Cancel — exit.")
  }
  answer,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),flags)
  if answer==6{return target,true}
  if answer!=7{return adbTarget{},false}
 }
 return adbTarget{},false
}
func startScan(force bool){
 if operationActive()||time.Now().Before(usbTestWait){return}
 if busy{if force{dirty=true};return}
 busy=true
 if force{dirty=true}
 gate:=scanGate{flow:usbFlow,blocked:recoveryBlocked,approved:recoveryApproved,approvedKey:recoveryKey,adbRecovery:adbRecovery}
 g:=generation
 go func(){
  r:=scan(gate);r.generation=g;results<-r
 }()
 render()
}
func tick(){
 handlePowerEvents()
 handleSDEvents()
 handleUSBTest()
 handleMSCEject()
 handleBulk()
 select{
 case r:=<-rebootResults:
  rebootPending=false;rebootStarted=false;generation++;dirty=true
  if r.sent{
   transitionUntil=time.Now().Add(15*time.Second)
   if recoveryBlocked{adbRecovery=adbRecoveryPermit{port:rebootQueued.port,until:time.Now().Add(enumerationTimeout)};usbFlow=handoff{}}
  }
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
  // Safety failures survive stale scan generations and unrelated USB events.
  if r.state=="error"{latchRecovery(r.detail);r.state=stateBlocked}
  if r.generation!=generation{
   cancelQueuedOperations()
   startScan(true);return
  }
  if r.state==stateBlocked{r.detail=recoveryReason}
  if r.state==stateReady&&recoveryBlocked&&!recoveryPermits(r){r.state=stateBlocked;r.detail=recoveryReason}
  observeBulkExit(r)
  observeHandoff(r)
  if r.state==stateReady&&recoveryBlocked{r.state=stateBlocked;r.detail=recoveryReason}
  if r.state==stateHandoffTimeout&&usbFlow.active()&&recoveryOwned{
   latchRecovery("USB handoff enumeration not confirmed")
  }
  if r.state==stateMSCWait&&r.key==""&&usbFlow.seen{r.state=stateMSCLost}
  if r.state=="none"&&(mscEjectWaiting||last.state==stateMSCEjected||last.state==stateMSCLost){r.state=stateMSCLost}
  last=r
  if page==1&&(r.state==stateBulkReady||r.state==stateBulkDriver){page=6}
  recordUSBTest(r)
  observeMSCEject(r)
  updateMSCPage(r)
  lastCompleted=time.Now()
  dirty=false
  if advancePending{advancePending=false;if r.state==stateReady&&!recoveryBlocked&&!usbFlow.active(){page=2;clearPowerHistory()}}
  render()
 default:
 }
 maybeStartADB()
 maybeStartMSCEject()
 maybeStartPower()
 maybeStartSD()
 maybeStartUSBTest()
 maybeStartBulk()
 if !operationActive()&&!busy&&time.Since(lastCompleted)>time.Second{startScan(false)}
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
 case 0x24: // WM_GETMINMAXINFO
  info:=(*minMaxInfo)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
  if info!=nil{
   minSize:=clientSize(650,560)
   info.MinTrackSize=point{minSize.Right-minSize.Left,minSize.Bottom-minSize.Top}
  }
  return 0
 case 0x05: // WM_SIZE
  if wp!=1{layoutUI()}
  return 0
 case wmClose:
  if rebootPending{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Дождитесь завершения команды ADB.","Wait for the ADB command.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return 0}
  if bulkActive{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Дождитесь завершения USB Bulk.","Wait for USB Bulk to finish.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return 0}
  if mscEjectActive{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Дождитесь ответа Windows на безопасное извлечение.","Wait for the Windows safe removal request.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return 0}
  if usbTestActive{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Дождитесь подключения диска.","Wait for the disk dispatch.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return 0}
  if sdActive{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Дождитесь окончания диагностики SD.","Wait for the SD diagnostic to finish.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return 0}
  if powerKind!=""{
   if powerKind=="monitor"{
    if !powerStarted{powerKind="";destroyWindow.Call(h)}else{closingAfterPower=true;stopMonitor()}
   }else{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Дождитесь завершения операции.","Wait for the operation to finish.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30)}
   return 0
  }
  destroyWindow.Call(h);return 0
 case wmDestroy:
  killTimer.Call(h,1);postQuit.Call(0);return 0
 case wmTimer:
  tick();return 0
 case wmDeviceChange:
  // Broadcast notifications describe any USB device. Treat them only as
  // scan invalidation, not as evidence the selected projector disappeared.
  if wp!=7&&wp!=0x8000&&wp!=0x8004{return 0}
  generation++;dirty=true;advancePending=false
  cancelQueuedOperations()
  render()
  if !busy&&!operationActive(){startScan(true)}
  return 0
 case wmCommand:
  switch wp&0xffff{
  case idLang:english=!english;render()
  case idLink:
   if activeURL=="confirm-recovery"{confirmRecovery()}else if activeURL=="show-msc-log"&&!operationActive(){page=5;render()}else if activeURL!=""&&activeURL!="show-msc-log"{openURL(activeURL)}
  case idLogo:openURL("https://github.com/Gpt-IdeaForge")
  case idChatLogo:openURL("https://chatgpt.com/")
  case idReboot:
   if activeADB&&!dirty&&!operationActive(){
    targetGeneration:=generation
    target,confirmed:=selectADBTarget(last.targets)
    if confirmed&&targetGeneration==generation&&!dirty&&!operationActive(){
     rebootPending=true;rebootStarted=false;rebootQueued=target;rebootGeneration=generation;render();maybeStartADB()
    }
   }
  case idNext:
   if canUseFEL()&&!advancePending{
    advancePending=true
    if !busy{startScan(false)}
    render()
   }
  case idMonitor:
   if powerKind=="monitor"{stopMonitor()}else if canUseFEL()&&(page==2||page==3){page=3;queuePower("monitor")}
  case idSD:if page==2&&canUseFEL(){page=4;render()}
  case idRunSD:queueSD()
  case idUSBTest:if page==2&&canUseFEL(){page=5;usbReadOnly=true;render()}
  case idRunUSBTest:queueUSBTest()
  case idMSCExit:queueMSCEject()
  case idBulk:if page==2&&canUseFEL(){page=6;render()}
  case idLEDInfo:if page==2&&!operationActive(){page=7;render()}
  case idLEDEnable:if page==7&&!operationActive(){v,_,_:=send.Call(controls["ledenable"],0xf0,0,0);usbLED=v==1};render()
  case idRunBulk:queueBulk(false)
  case idBulkExit:queueBulk(true)
  case idRAMRadio:selectUSBMedium(false)
  case idSDRadio:selectUSBMedium(true)
  case idRAMFill:if !usbUseSD&&!operationActive()&&!usbTestSession{usbFill=sendCheck()};render()
  case idRAMRO:if page==5&&canUseFEL()&&!usbTestSession{v,_,_:=send.Call(controls["ramro"],0xf0,0,0);usbReadOnly=v==1};render()
  case idRAMSize:if wp>>16==1{selectRAMSize()} // CBN_SELCHANGE
  case idPowerOff,idRestart:
   if page==2&&canUseFEL(){
    g:=generation;key:=last.key;kind:="poweroff"
    prompt:=tr("Выключить кубик через PMIC? При подключённом USB он может снова войти в FEL.","Power off the projector via PMIC? With USB connected it may enter FEL again.")
    if wp&0xffff==idRestart{kind="restart";prompt=tr("Перезагрузить кубик через watchdog? Это сброс процессора, а не полное отключение питания.","Reboot the projector via watchdog? This resets the processor, not its power supply.")}
    answer,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
    if answer==6&&g==generation&&key==last.key&&canUseFEL(){queuePower(kind)}
   }
  case idBack:if !operationActive()&&!mscEjectWaiting{if page>2&&canUseFEL(){page=2}else{page=1};render()}
  }
  return 0
 case wmDrawItem:
  // Draw inline links with an underline, link color and keyboard focus.
  // LPARAM is a pointer to a Windows-owned DRAWITEMSTRUCT for this message.
  item:=(*drawItem)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
  if item!=nil&&item.CtlID>=idLEDDotBase&&item.CtlID<idLEDDotBase+uint32(len(ledLegend)){
   fillRect.Call(item.HDC,uintptr(unsafe.Pointer(&item.Rect)),whiteBrush)
   entry:=ledLegend[item.CtlID-idLEDDotBase]
   brush,_,_:=createBrush.Call(entry.color);pen,_,_:=createPen.Call(0,uintptr(max(1,units(1,layoutDPI))),rgb(102,110,120))
   if brush!=0&&pen!=0{
    ob,_,_:=selectObject.Call(item.HDC,brush);op,_,_:=selectObject.Call(item.HDC,pen)
    d:=int32(units(10,layoutDPI));x:=(item.Rect.Left+item.Rect.Right-d)/2;y:=(item.Rect.Top+item.Rect.Bottom-d)/2
    ellipse.Call(item.HDC,uintptr(x),uintptr(y),uintptr(x+d),uintptr(y+d))
    selectObject.Call(item.HDC,op);selectObject.Call(item.HDC,ob)
   }
   if pen!=0{deleteObject.Call(pen)};if brush!=0{deleteObject.Call(brush)}
   return 1
  }
  if item!=nil&&item.CtlID==idLogo{paintBrand(item.HDC,item.Rect,ideaLogo,"IdeaForge",item.ItemState&0x10!=0);return 1}
  if item!=nil&&item.CtlID==idChatLogo{paintBrand(item.HDC,item.Rect,chatLogo,"ChatGPT",item.ItemState&0x10!=0);return 1}
  if item!=nil&&(item.CtlID==idLang||item.CtlID==idLink||item.CtlID==idBack){
   fillRect.Call(item.HDC,uintptr(unsafe.Pointer(&item.Rect)),whiteBrush)
   setBkMode.Call(item.HDC,1)
   if item.ItemState&4!=0{setTextColor.Call(item.HDC,rgb(128,128,128))}else{setTextColor.Call(item.HDC,rgb(27,88,157))}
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
 case wmCtlColorStatic,wmCtlColorEdit:
  if lp==controls["rule1"]||lp==controls["rule2"]{return ruleBrush}
  // Read-only EDIT controls receive WM_CTLCOLORSTATIC as well as static
  // labels. Transparent text is fine for labels but leaves old glyphs
  // behind in an EDIT when Windows scrolls/redraws only part of its client.
  // Keep the white background opaque for every scrollable text field.
  if lp!=0&&(lp==controls["powerlog"]||lp==controls["sdlog"]||lp==controls["usbtestlog"]||lp==controls["bulklog"]||lp==controls["detailScroll"]||lp==controls["bodyScroll"]){
   setBkColor.Call(wp,rgb(255,255,255))
   setBkMode.Call(wp,2) // OPAQUE
  }else{
   setBkMode.Call(wp,1) // TRANSPARENT for ordinary labels
  }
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
 if len(os.Args)>1&&os.Args[1]=="--msc-exit"{os.Exit(mscExitHelper(os.Args[1:]))}
 runtime.LockOSThread()
 mutex,_,err:=kernel.NewProc("CreateMutexW").Call(0,0,uintptr(unsafe.Pointer(w("Local\\IdeaForge.Cinemood.FEL.Toolkit"))))
 if mutex==0||err==syscall.Errno(183){
  if mutex!=0{syscall.CloseHandle(syscall.Handle(mutex))}
  msgBox.Call(0,uintptr(unsafe.Pointer(w("Cinemood FEL Toolkit is already running or cannot obtain the session lock."))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return
 }
 defer syscall.CloseHandle(syscall.Handle(mutex))
 initRecovery()
 setDpi.Call()
 dc,_,_:=getDC.Call(0)
 if dc!=0{n,_,_:=caps.Call(dc,88);if n>=96&&n<=384{scale=int(n)};releaseDC.Call(0,dc)}
 instance,_,_=module.Call(0)
 whiteBrush,_,_=createBrush.Call(rgb(255,255,255))
 loadLogo()
 ruleBrush,_,_=createBrush.Call(rgb(222,229,236))
 initDialogFonts()
 handCursor,_,_=loadCursor.Call(0,32649)
 cursor,_,_:=loadCursor.Call(0,32512)
 icon,_,_:=loadIcon.Call(0,32512)
 name:=w("IdeaForgeCinemoodFEL")
 wc:=windowClass{Style:3,Proc:syscall.NewCallback(wndProc),Instance:instance,Cursor:cursor,Icon:icon,IconSmall:icon,Brush:whiteBrush,ClassName:name}
 wc.Size=uint32(unsafe.Sizeof(wc))
 r,_,_:=reg.Call(uintptr(unsafe.Pointer(&wc)))
 if r==0{msgBox.Call(0,uintptr(unsafe.Pointer(w("Cannot register window"))),uintptr(unsafe.Pointer(w(windowTitle))),16);return}
 const style=windowStyle
 bounds:=clientSize(740,590)
 mainWindow,_,_=create.Call(0,uintptr(unsafe.Pointer(name)),uintptr(unsafe.Pointer(w(windowTitle))),style,0x80000000,0x80000000,uintptr(bounds.Right-bounds.Left),uintptr(bounds.Bottom-bounds.Top),0,0,instance,0)
 if mainWindow==0{msgBox.Call(0,uintptr(unsafe.Pointer(w("Cannot create window"))),uintptr(unsafe.Pointer(w(windowTitle))),16);return}
 initUI()
 show.Call(mainWindow,5)
 var msg message
 for{r,_,_:=getMessage.Call(uintptr(unsafe.Pointer(&msg)),0,0,0);if int32(r)<=0{break};translate.Call(uintptr(unsafe.Pointer(&msg)));dispatch.Call(uintptr(unsafe.Pointer(&msg)))}
 for _,f:=range []uintptr{font,smallFont,titleFont,statusFont,brandFont,linkFont,whiteBrush,ruleBrush}{if f!=0{deleteObject.Call(f)}}
}

func sendCheck()bool{v,_,_:=send.Call(controls["ramfill"],0xf0,0,0);return v==1}
