package main

import (
 "os"
 "path/filepath"
 "testing"
 "time"
)

func TestHandoffGate(t *testing.T){
 now:=time.Now()
 h:=handoff{mode:gadgetMSC,serial:"C4T0123456789ABCDEF",originKey:"FEL-A",port:"PORT-A",deadline:now.Add(time.Second)}
 g:=scanGate{flow:h}
 if g.felState("FEL-A","PORT-A",now)!=stateMSCWait{t.Fatal("old FEL accepted before gadget observed")}
 if g.felState("FEL-A","PORT-A",now.Add(2*time.Second))!=stateHandoffTimeout{t.Fatal("missing timeout")}
 r:=result{state:stateMSC,key:"USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF",port:"PORT-B"}
 if g.gadget(r).state!=stateMismatch{t.Fatal("wrong location accepted")}
 r.port="PORT-A";r.key="USB\\VID_1209&PID_0001\\C4T1111111111111111"
 if g.gadget(r).state!=stateMismatch{t.Fatal("wrong session accepted")}
 r.key="USB\\VID_1209&PID_0001\\C4T0123456789ABCDEF"
 if g.gadget(r).state!=stateMSC{t.Fatal("correct session rejected")}
 g.flow.seen=true
 r.port="PORT-B";if g.gadget(r).state!=stateMSC{t.Fatal("same MSC serial cannot move to another port")}
 r.port="PORT-A"
 if g.felState("FEL-B","PORT-B",now)!=stateHandoffTimeout{t.Fatal("unrelated FEL accepted")}
 if g.felState("FEL-A","PORT-A",now)!=stateReady{t.Fatal("same port FEL rejected")}
 if g.felState("FEL-A","",now)!=stateHandoffTimeout{t.Fatal("unknown return port accepted")}
 g.flow.deadline=now.Add(-time.Second)
 r.state=stateMSCParent
 if g.gadget(r).state!=stateMSCParentTimeout{t.Fatal("no disk-interface timeout")}
 r.state=stateMSCWait
 if g.gadget(r).state!=stateMSCDriverTimeout{t.Fatal("no inactive-driver timeout")}
 g=scanGate{blocked:true}
 if g.felState("FEL-A","PORT-A",now)!=stateBlocked{t.Fatal("recovery bypass")}
 g.approved=true;g.approvedKey="FEL-A"
 if g.felState("FEL-B","PORT-A",now)!=stateBlocked||g.felState("FEL-A","PORT-A",now)!=stateReady{t.Fatal("approval not bound to exact attachment")}
}

func TestRecoveryMarker(t *testing.T){
 oldPath,oldBlocked,oldApproved,oldOwned,oldKey,oldReason:=recoveryPath,recoveryBlocked,recoveryApproved,recoveryOwned,recoveryKey,recoveryReason
 defer func(){recoveryPath,recoveryBlocked,recoveryApproved,recoveryOwned,recoveryKey,recoveryReason=oldPath,oldBlocked,oldApproved,oldOwned,oldKey,oldReason}()
 recoveryPath=filepath.Join(t.TempDir(),"recovery.pending")
 recoveryBlocked=false;recoveryOwned=false;recoveryApproved=false
 if e:=beginProtected("test");e!=nil{t.Fatal(e)}
 if _,e:=os.Stat(recoveryPath);e!=nil{t.Fatal(e)}
 if e:=beginProtected("second");e==nil{t.Fatal("overlapping transaction")}
 finishProtected(true,"uncertain")
 if !recoveryBlocked{t.Fatal("uncertain transaction accepted")}
 if _,e:=os.Stat(recoveryPath);e!=nil{t.Fatal(e)}
 if e:=beginProtected("retry");e==nil{t.Fatal("automatic retry allowed")}
 if !clearRecovery(){t.Fatal("clear failed")}
 if e:=beginProtected("test");e!=nil{t.Fatal(e)}
 finishProtected(false,"")
 if recoveryBlocked||recoveryOwned{t.Fatal("successful transaction not released")}
 if _,e:=os.Stat(recoveryPath);!os.IsNotExist(e){t.Fatalf("marker remains: %v",e)}
}

func TestADBRecoveryGate(t *testing.T){
 now:=time.Now()
 g:=scanGate{blocked:true,adbRecovery:adbRecoveryPermit{port:"PCI#USB(1)",until:now.Add(time.Second)}}
 if g.felState("FEL-A","PCI#USB(1)",now)!=stateReady{t.Fatal("confirmed port rejected")}
 if g.felState("FEL-B","PCI#USB(2)",now)!=stateBlocked||g.felState("FEL-B","",now)!=stateBlocked{t.Fatal("unrelated FEL accepted")}
 if g.felState("FEL-A","PCI#USB(1)",now.Add(time.Second))!=stateBlocked{t.Fatal("expired permission")}
 if adbPhysicalPort("PCI#USB(1)#USBMI(1)")!="PCI#USB(1)"{t.Fatal("composite port not normalized")}
}
