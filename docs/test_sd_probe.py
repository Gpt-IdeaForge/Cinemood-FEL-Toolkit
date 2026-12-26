"""Small instruction-level simulation of the actual A32 binary and mocked MMC responses.
This is not an A33 hardware emulator; it checks return paths/command allowlist.
"""
import pathlib,struct,base64
P=pathlib.Path(__file__).parent
code=base64.b64decode((P.parent/'internal'/'sd'/'probe.b64').read_bytes())
ins=dict(zip(range(0x2000,0x2000+len(code),4),struct.unpack('<'+'I'*(len(code)//4),code)))
MASK=0xffffffff
BASE=0x01c11000
def run(mode):
    r=[0]*16; r[13]=0x5b00; r[14]=0xdeadbee0; pc=0x2000
    z=c=False; mem={}; irq=resp=arg=0; tries=0; cmds=[]; fifo=0; last=0
    def load(a):
        nonlocal fifo,irq
        if a==BASE+0x38:
            if last==17 and fifo>=128 and mode!='done-timeout': return irq|8
            if last==17 and mode=='data-irq' and fifo>=8: return irq|0x100
            return irq
        if a==BASE+0x3c:
            if last==7 and mode=='select-busy':return 0x200
            if last==17 and mode=='fifo-timeout':return 4
            return 0
        if a==BASE+0x200:
            assert last==17 and fifo<128
            val=0xaabb0000+fifo; fifo+=1; return val
        if a==BASE+0x20:return resp
        if a==BASE+0x24:return 0x12340000 if last==9 else 0x11223344
        if a==BASE+0x28:return 0x0000003f if last==9 else 0x55667788
        if a==BASE+0x2c:return 0x40000000 if last==9 else 0xaabbccdd
        return mem.get(a,0)
    def store(a,x):
        nonlocal irq,resp,arg,tries,last,fifo
        if a==BASE+0x38: irq=0; return
        if a==BASE+0x1c: arg=x; return
        if a==BASE+0x18:
            assert x in [0x80008000,0x80000148,0x80000177,0x80000069,0x800001c2,0x80000143,0x80000147,0x800001c9,0x80002351],hex(x)
            idx=x&63; last=idx; cmds.append((idx,arg)); irq=4
            if idx==0:
                assert arg==0
                if mode=='timeout':irq=0
                if mode=='irq-error':irq=0x100
            elif idx==8:
                assert arg==0x1aa
                resp=0x155 if mode=='bad-echo' else 0x1aa
            elif idx==55:
                assert arg==0
                resp=0 if mode=='bad-app' else 0x120
            elif idx==41:
                assert arg in [0,0x40060000]
                if arg: tries+=1
                resp=0x40ff8000
                if mode=='bad-voltage' and not arg:resp=0x40008000
                if tries>=4 and mode not in ['stuck','bad-voltage']:
                    resp=0x80ff8000 if mode=='std-capacity' else 0xc0ff8000
            elif idx==2: assert arg==0; resp=0xa1719853
            elif idx==3: assert arg==0; resp=0x1388e000 if mode=='bad-rca' else 0x13880520
            elif idx==7: assert arg==0x13880000; resp=0x700
            elif idx==9: assert arg==0x13880000; resp=0x00000000
            elif idx==17:
                assert arg in (0,16,2048)
                fifo=0
                resp=0x40000900 if (mode=='bad-r1' or mode=='second-error' and arg==16) else 0x900
            return
        if a in (BASE,BASE+0x10,BASE+0x14):
            assert x==(0x80000000 if a==BASE else 512); mem[a]=x; return
        assert (0x2600<=a<0x2d00) or (0x5a00<=a<0x5b00),hex(a)
        mem[a]=x&MASK
    for _ in range(1200000):
        if pc==0xdeadbee0:break
        op=ins[pc]; cond=op>>28
        # The bounded decrement-only delay loop is safe to fast-forward.
        if op==0xe2533001 and (r[3]==0x4000 or mode=='select-busy' and last==7 or mode=='fifo-timeout' and last==17 or mode=='done-timeout' and fifo==128 or mode=='timeout' and last==0):
            assert op==0xe2533001
            r[3]=1
        nxt=pc+4
        if not (cond in (14,15) or cond==0 and z or cond==1 and not z or cond==2 and c):
            pc=nxt;continue
        def val(i):return pc+8 if i==15 else r[i]
        if op==0xf57ff04f:pass
        elif op&0x0ffffff0==0x012fff10:nxt=r[op&15]
        elif op&0x0e000000==0x0a000000:
            off=op&0xffffff
            if off&0x800000:off-=1<<24
            nxt=pc+8+off*4
            if op&(1<<24):r[14]=pc+4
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
    print(mode, 'status',status,'attempts',mem[0x260c], 'last CMD',mem[0x2608], 'OCR',hex(mem.get(0x261c,0)), 'commands',len(cmds))
    if status==0:
        assert mem[0x263c]==512 and fifo==128 and mem[0x265c]==3
        assert [x for x in cmds if x[0]==17]==[(17,0),(17,16),(17,2048)]
        for base in (0x2700,0x2900,0x2b00):
            assert [mem[base+4*i] for i in range(128)]==[0xaabb0000+i for i in range(128)]
    if mode=='second-error':
        assert mem[0x265c]==1 and [x for x in cmds if x[0]==17]==[(17,0),(17,16)]
    return status,mem[0x260c]
assert run('ready')==(0,4)
assert run('stuck')==(1,1500)
assert run('timeout')==(2,0)
assert run('irq-error')==(3,0)
assert run('bad-echo')==(4,0)
assert run('bad-app')==(5,0)
assert run('bad-voltage')==(6,0)
assert run('std-capacity')==(7,4)

assert run('bad-rca')==(8,4)
assert run('select-busy')==(9,4)
assert run('bad-r1')==(10,4)
assert run('fifo-timeout')==(11,4)
assert run('done-timeout')==(12,4)
assert run('data-irq')==(13,4)

assert run('second-error')==(10,4)
