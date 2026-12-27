package fel

import (
 "encoding/binary"
 "fmt"
 "io"
 "strings"
)

const mscTraceAddress uint32=0x4c00
const mscTraceSize=1024
const mscTraceCount=62

type MSCTraceEntry struct{ Sequence,Event,A,B,C uint32 }
type MSCTrace struct{ Valid bool; Count,Reason uint32; Entries []MSCTraceEntry }

// No MMIO or SRAM writes. BROM may overwrite this volatile diagnostic area
// after re-entry; never accept an incomplete trace or the wrong session.
func ReadMSCTrace(rw io.ReadWriter,v Version,serial string)(MSCTrace,error){
 if !v.Supported()||len(serial)!=19||!strings.HasPrefix(serial,"CFT"){return MSCTrace{},fmt.Errorf("invalid MSC trace request")}
 b,e:=readMemory(rw,mscTraceAddress,mscTraceSize)
 if e!=nil{return MSCTrace{},e}
 return parseMSCTrace(b,serial),nil
}
func parseMSCTrace(b []byte,serial string)MSCTrace{
 if len(b)!=mscTraceSize||len(serial)!=19||string(b[4:23])!=serial||b[23]!=0{return MSCTrace{}}
 w:=func(off int)uint32{return binary.LittleEndian.Uint32(b[off:])}
 if w(0)!=0x34524354{return MSCTrace{}}
 count,reason:=w(24),w(28)
 if count==0||count>0xffffff||reason>2{return MSCTrace{}}
 first:=uint32(1)
 if count>mscTraceCount{first=count-mscTraceCount+1}
 out:=MSCTrace{Valid:true,Count:count,Reason:reason}
 for i:=first;i<=count;i++{
  off:=32+int((i-1)%mscTraceCount)*16
  code:=w(off)
  if code&0xffffff!=i||code>>24<1||code>>24>16{return MSCTrace{}}
  out.Entries=append(out.Entries,MSCTraceEntry{i,code>>24,w(off+4),w(off+8),w(off+12)})
 }
 return out
}
func(t MSCTrace) String()string{
 if !t.Valid{return "SRAM MSC trace unavailable (lost during BootROM re-entry, reset or power-off)."}
 var b strings.Builder
 fmt.Fprintf(&b,"SRAM MSC trace: %d / %d events, exit reason %d (0=no exit, 1=SCSI eject, 2=VBUS lost)\r\n",len(t.Entries),t.Count,t.Reason)
 for _,e:=range t.Entries{
  var line string
  switch e.Event{
  case 1:line=fmt.Sprintf("START flags=%X blocks=%d",e.A,e.B)
  case 2:line=fmt.Sprintf("USB IRQ=%02X POWER=%02X DEVCTL=%02X",e.A,e.B,e.C)
  case 3:line=fmt.Sprintf("SETUP type=%02X req=%02X value=%04X index=%04X len=%d",e.A>>24,(e.A>>16)&255,e.A&65535,e.B,e.C)
  case 4:line=fmt.Sprintf("CONFIG %d packet=%d POWER=%02X",e.A,e.B,e.C)
  case 5:line=fmt.Sprintf("CBW tag=%08X length=%d dir=%02X CDBlen=%d opcode=%02X",e.A,e.B,e.C>>24,(e.C>>16)&255,e.C&255)
  case 6:line=fmt.Sprintf("CSW tag=%08X residue=%d status=%d sense=%02X/%02X/%02X",e.A,e.B,e.C&255,(e.C>>8)&255,(e.C>>16)&255,e.C>>24)
  case 7:line=fmt.Sprintf("SD ERROR LBA=%d IRQ=%08X R1=%08X",e.A,e.B,e.C)
  case 8:line=fmt.Sprintf("BOT RESET INhalt=%d OUThalt=%d epoch=%d",e.A,e.B,e.C)
  case 9:line=fmt.Sprintf("EP%d HALT=%d epoch=%d",e.A,e.B,e.C)
  case 10:line=fmt.Sprintf("USB TIMEOUT ep=%d status=%08X epoch=%d",e.A,e.B,e.C)
  case 11:line=fmt.Sprintf("EXIT reason=%d epoch=%d POWER=%02X",e.A,e.B,e.C)
  case 12:line=fmt.Sprintf("BAD CBW/OUT length=%d expected=%d packet=%d",e.A,e.B,e.C)
  case 13:line=fmt.Sprintf("SET ADDRESS %d",e.A)
  case 14:line=fmt.Sprintf("BOT result=%d epoch=%d commandEpoch=%d",int32(e.A),e.B,e.C)
  case 15,16:
   raw:=make([]byte,12);for i,v:=range []uint32{e.A,e.B,e.C}{binary.LittleEndian.PutUint32(raw[i*4:],v)}
   if e.Event==16{raw=raw[:4];line=fmt.Sprintf("CDB tail % X",raw)}else{line=fmt.Sprintf("CDB % X",raw)}
  }
  fmt.Fprintf(&b,"%03d %s\r\n",e.Sequence,line)
 }
 return strings.TrimSpace(b.String())
}
