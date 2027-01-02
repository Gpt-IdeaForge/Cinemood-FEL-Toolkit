package winusb

import ("fmt"; "syscall"; "testing")

func TestMediaReadOnly(t *testing.T){
 for _,c:=range []struct{err error;ro,fail bool}{
  {nil,false,false},
  {syscall.Errno(19),true,false},
  {fmt.Errorf("wrapped: %w",syscall.Errno(19)),true,false},
  {syscall.Errno(5),false,true},
  {syscall.Errno(1),false,true},
  {syscall.Errno(21),false,true},
 }{
  got,e:=mediaReadOnly(c.err)
  if got!=c.ro||(e!=nil)!=c.fail{t.Fatalf("mediaReadOnly(%v)=%t,%v",c.err,got,e)}
 }
}
