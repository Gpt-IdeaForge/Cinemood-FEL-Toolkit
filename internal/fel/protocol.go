// Package fel implements the read-only version request of the Allwinner USB BootROM protocol.
package fel

import (
 "encoding/binary"
 "fmt"
 "io"
)

const A33 uint32 = 0x1667
type Version struct {
 SoC uint32
 Protocol uint16
 Scratchpad uint32
}
func (v Version) Supported() bool { return v.SoC == A33 && v.Protocol == 1 }

func header(size uint32, direction uint16) []byte {
 b := make([]byte, 32)
 copy(b, "AWUC")
 binary.LittleEndian.PutUint32(b[8:], size)
 binary.LittleEndian.PutUint32(b[12:], 0x0c000000)
 binary.LittleEndian.PutUint16(b[16:], direction)
 binary.LittleEndian.PutUint32(b[18:], size)
 return b
}
func writeAll(w io.Writer, b []byte) error {
 for len(b)>0 {
  n,e:=w.Write(b)
  if e!=nil{return e}
  if n<=0||n>len(b){return io.ErrShortWrite}
  b=b[n:]
 }
 return nil
}
func ack(r io.Reader) error {
 b:=make([]byte,13)
 if _,e:=io.ReadFull(r,b);e!=nil{return e}
 if string(b[:4])!="AWUS" {return fmt.Errorf("invalid AWUS acknowledgement: %x", b)}
 return nil
}
func receive(rw io.ReadWriter, n uint32) ([]byte,error) {
 if e:=writeAll(rw,header(n,0x11));e!=nil{return nil,e}
 b:=make([]byte,n)
 if _,e:=io.ReadFull(rw,b);e!=nil{return nil,e}
 return b,ack(rw)
}
// QueryVersion does not access memory, storage, or power-management registers.
// The caller must exclusively own the transport and close it after an error.
func QueryVersion(rw io.ReadWriter) (Version,error) {
 var v Version
 req:=make([]byte,16)
 binary.LittleEndian.PutUint32(req,1)
 if e:=writeAll(rw,header(16,0x12));e!=nil{return v,fmt.Errorf("version header: %w",e)}
 if e:=writeAll(rw,req);e!=nil{return v,fmt.Errorf("version request: %w",e)}
 if e:=ack(rw);e!=nil{return v,fmt.Errorf("version request acknowledgement: %w",e)}
 b,e:=receive(rw,32)
 if e!=nil{return v,fmt.Errorf("version response: %w",e)}
 if string(b[:8])!="AWUSBFEX"{return v,fmt.Errorf("invalid FEL version signature: %x",b[:8])}
 status,e:=receive(rw,8)
 if e!=nil{return v,fmt.Errorf("version status: %w",e)}
 // The documented status packet has a magic word 0xFFFF and a zero status.
 if binary.LittleEndian.Uint32(status[:4])!=0xffff || binary.LittleEndian.Uint32(status[4:])!=0 {
  return v,fmt.Errorf("unexpected FEL status: %x",status)
 }
 v.SoC=(binary.LittleEndian.Uint32(b[8:])>>8)&0xffff
 v.Protocol=binary.LittleEndian.Uint16(b[16:])
 v.Scratchpad=binary.LittleEndian.Uint32(b[20:])
 return v,nil
}
