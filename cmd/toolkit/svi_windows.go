package main

// Windows Search's removable-drive policy is a machine-wide mitigation,
// not a guarantee that Windows or another program will never create SVI.
import (
 "fmt"
 "os"
 "os/exec"
 "syscall"
 "unsafe"
)

const sviKey = `SOFTWARE\Policies\Microsoft\Windows\Windows Search`
const sviValue = "DisableRemovableDriveIndexing"
const sviBackupKey = `SOFTWARE\IdeaForge\CinemoodFELToolkit`
const sviBackupValue = "OriginalRemovableDriveIndexing"
const keyRead64 = 0x20019|0x100

// 0 = absent, 1 = DWORD 0, 2 = DWORD 1, -1 = unknown/unexpected.
func readDWORDState(path,name string) int {
 var h syscall.Handle
 e:=syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE,w(path),0,keyRead64,&h)
 if e==syscall.ERROR_FILE_NOT_FOUND{return 0}
 if e!=nil{return -1}
 defer syscall.RegCloseKey(h)
 var typ,n,v uint32; n=4
 e=syscall.RegQueryValueEx(h,w(name),nil,&typ,(*byte)(unsafe.Pointer(&v)),&n)
 if e==syscall.ERROR_FILE_NOT_FOUND{return 0}
 if e!=nil||typ!=syscall.REG_DWORD||n!=4||v>1{return -1}
 return int(v)+1
}
func sviState()int{return readDWORDState(sviKey,sviValue)}
func sviStatus()string{
 switch sviState(){
 case 2:return tr("Индексация съёмных дисков отключена (политика Windows).","Removable-drive indexing disabled (Windows policy).")
 case 0,1:return tr("Индексация съёмных дисков не отключена.","Removable-drive indexing is not disabled.")
 default:return tr("Не удалось проверить политику индексации.","Unable to verify indexing policy.")
 }
}
func regChange(path,name string,set bool,value int)error{
 args:=[]string{"delete",`HKLM\`+path,"/v",name,"/f","/reg:64"}
 if set{args=[]string{"add",`HKLM\`+path,"/v",name,"/t","REG_DWORD","/d",fmt.Sprint(value),"/f","/reg:64"}}
 // Use the system executable, not an arbitrary PATH executable.
 var dir [260]uint16
 length,_,_:=kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&dir[0])),uintptr(len(dir)))
 if length==0||length>=uintptr(len(dir)){return fmt.Errorf("Windows system directory unavailable")}
 c:=exec.Command(syscall.UTF16ToString(dir[:])+`\reg.exe`,args...)
 c.SysProcAttr=&syscall.SysProcAttr{HideWindow:true}
 if e:=c.Run();e!=nil{return fmt.Errorf("registry update: %w",e)}
 return nil
}
func changeSVIPolicy(protect bool)error{
 state,backup:=sviState(),readDWORDState(sviBackupKey,sviBackupValue)
 if state<0||backup<0{return fmt.Errorf("unexpected registry data; no changes made")}
 if protect{
  if state==2{return nil} // existing policy belongs to Windows/admin, not us
  if backup==0{
   // Backup before changing the policy: DWORD 0 means absent, 1 means prior DWORD 0.
   if e:=regChange(sviBackupKey,sviBackupValue,true,state);e!=nil{return e}
  }else if backup!=state+1{return fmt.Errorf("policy changed externally; restore or inspect it first")}
  if e:=regChange(sviKey,sviValue,true,1);e!=nil{return e}
  if sviState()!=2{return fmt.Errorf("policy change not verified")}
  return nil
 }
 if backup==0{return fmt.Errorf("no toolkit-owned policy backup; existing administrator policy left unchanged")}
 if state!=2&&state!=backup-1{return fmt.Errorf("policy changed externally; existing value left unchanged")}
 if state==2{
  if e:=regChange(sviKey,sviValue,backup==2,0);e!=nil{return e}
 }
 if sviState()!=backup-1{return fmt.Errorf("original policy restoration not verified")}
 return regChange(sviBackupKey,sviBackupValue,false,0)
}
// Only explicit, narrowly scoped elevated helper entrypoints are accepted.
func sviHelper()bool{
 if len(os.Args)!=2{return false}
 protect:=os.Args[1]=="--svi-policy-enable"
 if !protect&&os.Args[1]!="--svi-policy-restore"{return false}
 if e:=changeSVIPolicy(protect);e!=nil{
  msgBox.Call(0,uintptr(unsafe.Pointer(w(e.Error()))),uintptr(unsafe.Pointer(w(windowTitle))),0x10)
 }else{
  msgBox.Call(0,uintptr(unsafe.Pointer(w("Windows indexing policy updated / Политика индексации Windows изменена."))),uintptr(unsafe.Pointer(w(windowTitle))),0x40)
 }
 return true
}
func sviButton(){
 if page!=5||operationActive()||usbTestSession{return}
 state,backup:=sviState(),readDWORDState(sviBackupKey,sviBackupValue)
 if state<0||backup<0{
  msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Не удалось прочитать политику или резервное значение. Изменения не выполнялись.","Cannot read the policy or saved value. No changes were made.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30);return
 }
 protect:=backup==0
 if protect&&state==2{
  msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Индексация уже отключена вне программы. Существующая политика администратора не изменяется.","Indexing is already disabled outside the toolkit. Existing administrator policy is left unchanged.")))),uintptr(unsafe.Pointer(w(windowTitle))),0x40);return
 }
 prompt:=tr("Отключить индексацию всех съёмных дисков в Windows? Нужны права администратора. Это уменьшает вероятность создания System Volume Information, но не гарантирует, что папка не появится. Исходная настройка будет сохранена для восстановления.","Disable indexing of all removable drives in Windows? Administrator rights required. This reduces the likelihood of System Volume Information being created, but does not guarantee its absence. The original setting is saved for restoration.")
 arg:="--svi-policy-enable"
 if !protect{arg="--svi-policy-restore";prompt=tr("Восстановить исходную политику индексации съёмных дисков? Нужны права администратора.","Restore the original removable-drive indexing policy? Administrator rights required.")}
 ans,_,_:=msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(prompt))),uintptr(unsafe.Pointer(w(windowTitle))),0x124)
 if ans!=6{return}
 path,e:=os.Executable();if e!=nil{return}
 ret,_,_:=shellExec.Call(mainWindow,uintptr(unsafe.Pointer(w("runas"))),uintptr(unsafe.Pointer(w(path))),uintptr(unsafe.Pointer(w(arg))),0,1)
 if ret<=32{msgBox.Call(mainWindow,uintptr(unsafe.Pointer(w(tr("Изменение не запущено (UAC отменён или ошибка).","Change not started (UAC cancelled or error).")))),uintptr(unsafe.Pointer(w(windowTitle))),0x30)}
 render()
}
