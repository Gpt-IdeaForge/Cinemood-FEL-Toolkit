package main

import (
 "bytes"
 _ "embed"
 "encoding/base64"
 "image/png"
 "unsafe"
)

//go:embed ideaforge-logo.png.b64
var logoBase64 string
var logoPixels []byte
var logoWidth,logoHeight int
type bitmapHeader struct{
 Size uint32
 Width,Height int32
 Planes,Bits uint16
 Compression,ImageSize uint32
 XPels,YPels int32
 ColorsUsed,ColorsImportant uint32
}
func loadLogo(){
 raw,e:=base64.StdEncoding.DecodeString(logoBase64);if e!=nil{return}
 img,e:=png.Decode(bytes.NewReader(raw));if e!=nil{return}
 b:=img.Bounds();logoWidth=b.Dx();logoHeight=b.Dy()
 logoPixels=make([]byte,logoWidth*logoHeight*4)
 for y:=0;y<logoHeight;y++{for x:=0;x<logoWidth;x++{
  r,g,bl,_:=img.At(b.Min.X+x,b.Min.Y+y).RGBA()
  i:=(y*logoWidth+x)*4
  logoPixels[i]=byte(bl>>8);logoPixels[i+1]=byte(g>>8);logoPixels[i+2]=byte(r>>8)
 }}
}
func paintLogo(dc uintptr,r rectangle){
 fillRect.Call(dc,uintptr(unsafe.Pointer(&r)),whiteBrush)
 if len(logoPixels)==0{return}
 h:=bitmapHeader{Size:40,Width:int32(logoWidth),Height:-int32(logoHeight),Planes:1,Bits:32}
 gdi.NewProc("SetStretchBltMode").Call(dc,4)
 gdi.NewProc("StretchDIBits").Call(dc,uintptr(r.Left),uintptr(r.Top),uintptr(r.Right-r.Left),uintptr(r.Bottom-r.Top),0,0,uintptr(logoWidth),uintptr(logoHeight),uintptr(unsafe.Pointer(&logoPixels[0])),uintptr(unsafe.Pointer(&h)),0,0xcc0020)
}
