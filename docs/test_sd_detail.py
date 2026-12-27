"""Instruction-level model for the extended read-only A33 helper."""
import pathlib,struct,base64
P=pathlib.Path(__file__).parent
code=base64.b64decode((P.parent/'internal'/'sd'/'detail.b64').read_bytes())
ins=dict(zip(range(0x2000,0x2000+len(code),4),struct.unpack('<'+'I'*(len(code)//4),code)))
MASK=0xffffffff
BASE=0x01c11000
def run(mode, length=0, fault=None, start=16):
    r=[0]*16; r[13]=0x5b00; r[14]=0xdeadbee0; pc=0x2000
    z=c=False; mem={0x26c0:mode,0x26c4:0x13880000,0x26c8:start,0x26cc:length}; irq=resp=arg=0;cmds=[];fifo=0;last=0;n=0
    def load(a):
        nonlocal fifo,irq
        if a==BASE+0x38:
            if n and fifo>=n//4 and fault!='done':return irq|8
            if fault=='irq' and n and fifo>=1:return irq|0x100
            return irq
        if a==BASE+0x3c:return 4 if n and fault=='fifo' else 0
        if a==BASE+0x200:
            assert n and fifo<n//4
            val=(arg*128+fifo)&MASK;fifo+=1;return val
        if a==BASE+0x20:return resp
        return mem.get(a,0)
    def store(a,x):
        nonlocal irq,resp,arg,last,fifo,n
        if a==BASE+0x38:irq=0;return
        if a==BASE+0x1c:arg=x;return
        if a==BASE+0x18:
            assert x in [0x8000014d,0x80000177,0x80002373,0x8000234d,0x80000146,0x80002346,0x80002351],hex(x)
            last=x&63;cmds.append((x,arg));irq=4;n=0;fifo=0
            if x==0x8000014d:assert arg==0x13880000;resp=0x900
            elif last==55:assert arg==0x13880000;resp=0x900 if fault=='app' else 0x920
            elif x==0x80000146:assert arg==(2 if mode==2 else 0);resp=0x900
            else:
                n=mem[BASE+0x14]
                assert (last==51 and arg==0 and n==8) or (last==13 and arg==0 and n==64) or (last==17 and arg>=start and n==512) or (last==6 and arg==(0x00fffff1 if mode==3 else 0x80fffff1) and n==64)
                resp=0x40000900 if fault=='r1' or (fault=='second' and arg==start+1) else 0x900
            if fault=='cmd' and last==13:irq=0
            return
        if a in (BASE,BASE+0x10,BASE+0x14,BASE+0xc):
            assert (a==BASE and x==0x80000000) or (a in (BASE+0x10,BASE+0x14) and x in (8,64,512)) or (a==BASE+0xc and x==(1 if mode==2 else 0) and mode in (2,5))
            mem[a]=x;return
        assert (0x2600<=a<0x2d00) or (0x5a00<=a<0x5b00),hex(a)
        mem[a]=x&MASK
    for _ in range(1200000):
        if pc==0xdeadbee0:break
        op=ins[pc]; cond=op>>28
        # The bounded decrement-only delay loop is safe to fast-forward.
        if op==0xe2533001 and (fault=='fifo' and pc==0x23b0 or fault=='done' and pc==0x23dc or fault=='cmd' and last==13):
            assert op==0xe2533001
            r[3]=1
        nxt=pc+4
        if not (cond in (14,15) or cond==0 and z or cond==1 and not z or cond==2 and c or cond==3 and not c or cond==8 and c and not z):
            pc=nxt;continue
        def val(i):return pc+8 if i==15 else r[i]
        if op==0xf57ff04f:pass
        elif op&0x0ffffff0==0x012fff10:nxt=r[op&15]
        elif op&0x0e000000==0x0a000000:
            off=op&0xffffff
            if off&0x800000:off-=1<<24
            nxt=pc+8+off*4
            if op&(1<<24):r[14]=pc+4
        elif op==0xe52de004:
            r[13]-=4;store(r[13],r[14])
        elif op==0xe49de004:
            r[14]=load(r[13]);r[13]+=4
        elif op==0xe92d5ff0:
            regs=[i for i in range(16) if op&(1<<i)]
            r[13]-=4*len(regs)
            for i,j in enumerate(regs):store(r[13]+4*i,r[j])
        elif op==0xe8bd5ff0:
            regs=[i for i in range(16) if op&(1<<i)]
            for i,j in enumerate(regs):r[j]=load(r[13]+4*i)
            r[13]+=4*len(regs)
        elif op&0x0ff00000 in (0x03000000,0x03400000):
            imm=((op>>4)&0xf000)|(op&0xfff);rd=(op>>12)&15
            r[rd]=imm if op&0x0ff00000==0x03000000 else (r[rd]&0xffff)|(imm<<16)
        elif op==0xe7eb3050:r[3]=r[0]&0xfff
        elif op&0x0c000000==0x04000000:
            assert op&0x02000000==0 and op&0x01000000 and not op&0x00200000
            base=val((op>>16)&15);rd=(op>>12)&15
            addr=base+(op&0xfff)*(1 if op&0x00800000 else -1)
            if op&0x00100000:r[rd]=load(addr)
            else:store(addr,r[rd])
        elif op&0x0c000000==0:
            opc=(op>>21)&15; a=val((op>>16)&15);rd=(op>>12)&15
            if op&0x02000000:
                rot=((op>>8)&15)*2;b=op&255;b=((b>>rot)|(b<<(32-rot)))&MASK
            else:
                assert not op&0x70
                b=(val(op&15)<<((op>>7)&31))&MASK
            if opc in (0,8):v=a&b
            elif opc in (2,10):v=(a-b)&MASK;c=a>=b
            elif opc==4:v=(a+b)&MASK
            elif opc==12:v=a|b
            elif opc==13:v=b
            elif opc==15:v=(~b)&MASK
            else:raise AssertionError((hex(pc),hex(op)))
            if op&0x100000 or opc in (8,10):z=v==0
            if opc not in (8,10):r[rd]=v
        else:raise AssertionError((hex(pc),hex(op)))
        pc=nxt
    else:raise AssertionError('step limit')
    assert r[13]==0x5b00 and r[14]==0xdeadbee0
    assert mem[0x2600]==0x53445233
    status=mem[0x2604]
    print('detail',mode,length,fault,status, 'commands',len(cmds))
    if status==0 and mode==0:
        assert mem[0x2624]==7 and [a&63 for a,b in cmds]==[13,55,51,55,13]
        assert [mem[0x2700+i*4] for i in range(2)]==[0,1]
        assert [mem[0x2710+i*4] for i in range(16)]==list(range(16))
    if status==0 and mode in (2,5):
        assert mem[0x2624]==8 and mem[BASE+0xc]==(1 if mode==2 else 0) and [a&63 for a,b in cmds]==[55,6]
    if status==0 and mode in (3,4):
        assert mem[0x2624]==16 and mem[0x2618]==64 and cmds==[(0x80002346,0x00fffff1 if mode==3 else 0x80fffff1)]
        assert [mem[0x2780+i*4] for i in range(16)]==[((cmds[0][1]*128+i)&MASK) for i in range(16)]
    if status==0 and mode==1:
        assert mem[0x260c]==(length+511)//512 and mem[0x261c]==sum(range(start*128,start*128+length//4))&MASK
        assert [b for a,b in cmds]==list(range(start,start+(length+511)//512))
        assert [mem[0x2900+i*4] for i in range(128)]==list(range(start*128,(start+1)*128))
    if fault=='second':
        assert mem[0x260c]==1 and len(cmds)==2
    return status
assert run(0)==0
assert run(2)==0
assert run(5)==0
assert run(3)==0
assert run(4)==0
assert run(4,fault="r1")==10
assert run(1,4)==0
assert run(1,524)==0
assert run(1,4096)==0
assert run(1,0)==14
assert run(1,0x200004)==14
assert run(0,fault='app')==5
assert run(1,512,'r1')==10
assert run(1,1024,'second')==10
assert run(1,512,'fifo')==11
assert run(1,512,'done')==12
assert run(1,512,'irq')==13
assert run(0,fault='cmd')==2

assert run(1,1024,start=0)==0
