import sys, base64, hashlib, pathlib
src, binary, out=map(pathlib.Path,sys.argv[1:]); b=binary.read_bytes()
assert 0<len(b)<=8192 and len(b)%4==0
s=src.read_text(encoding='utf-8-sig').replace('@PAYLOAD@',base64.b64encode(b).decode()).replace('@SHA256@',hashlib.sha256(b).hexdigest().upper()).replace('@LENGTH@',str(len(b)))
out.write_text(s,encoding='utf-8-sig')
