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
//go:embed chatgpt-logo.png.b64
var chatBase64 string

type brandImage struct {pixels []byte; width,height int}
var ideaLogo,chatLogo brandImage
type bitmapHeader struct{
 Size uint32
 Width,Height int32
 Planes,Bits uint16
 Compression,ImageSize uint32
 XPels,YPels int32
 ColorsUsed,ColorsImportant uint32
}
func decodeLogo(encoded string)brandImage{
 var result brandImage
 raw,e:=base64.StdEncoding.DecodeString(encoded);if e!=nil{return result}
 img,e:=png.Decode(bytes.NewReader(raw));if e!=nil{return result}
 b:=img.Bounds();result.width=b.Dx();result.height=b.Dy()
 result.pixels=make([]byte,result.width*result.height*4)
 for y:=0;y<result.height;y++{for x:=0;x<result.width;x++{
  r,g,bl,a:=img.At(b.Min.X+x,b.Min.Y+y).RGBA()
  // RGBA() returns premultiplied components; composite against the white footer.
  i:=(y*result.width+x)*4
  result.pixels[i]=byte((bl+65535-a)>>8)
  result.pixels[i+1]=byte((g+65535-a)>>8)
  result.pixels[i+2]=byte((r+65535-a)>>8)
 }}
 return result
}
func loadLogo(){ideaLogo=decodeLogo(logoBase64);chatLogo=decodeLogo(chatBase64)}
func paintBrand(dc uintptr,rect rectangle,img brandImage,name string,focused bool){
 fillRect.Call(dc,uintptr(unsafe.Pointer(&rect)),whiteBrush)
 size:=int32(units(27,layoutDPI))
 top:=rect.Top+(rect.Bottom-rect.Top-size)/2
 left:=rect.Left+int32(units(3,layoutDPI))
 if len(img.pixels)>0{
  h:=bitmapHeader{Size:40,Width:int32(img.width),Height:-int32(img.height),Planes:1,Bits:32}
  gdi.NewProc("SetStretchBltMode").Call(dc,4)
  gdi.NewProc("StretchDIBits").Call(dc,uintptr(left),uintptr(top),uintptr(size),uintptr(size),0,0,uintptr(img.width),uintptr(img.height),uintptr(unsafe.Pointer(&img.pixels[0])),uintptr(unsafe.Pointer(&h)),0,0xcc0020)
 }
 old,_,_:=selectObject.Call(dc,brandFont)
 setBkMode.Call(dc,1)
 setTextColor.Call(dc,rgb(30,46,61))
 labelRect:=rect;labelRect.Left=left+size+int32(units(7,layoutDPI))
 drawText.Call(dc,uintptr(unsafe.Pointer(w(name))),^uintptr(0),uintptr(unsafe.Pointer(&labelRect)),0x20|0x4|0x800)
 selectObject.Call(dc,old)
 if focused{drawFocus.Call(dc,uintptr(unsafe.Pointer(&rect)))}
}
