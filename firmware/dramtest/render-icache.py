#!/usr/bin/env python3
"""Embed a locally compiled ARM helper into the PowerShell wrapper."""
import base64
import hashlib
import pathlib
import sys
if len(sys.argv) != 4:
    raise SystemExit("usage: render-icache.py template binary output.ps1")
template, binary, output = map(pathlib.Path, sys.argv[1:])
data = binary.read_bytes()
if not 0 < len(data) <= 4096:
    raise SystemExit("Invalid SRAM payload size")
text = template.read_text(encoding="utf-8")
for key, value in {
    "@BASE64@": base64.b64encode(data).decode("ascii"),
    "@SHA256@": hashlib.sha256(data).hexdigest().upper(),
    "@LENGTH@": str(len(data)),
}.items():
    if text.count(key) != 1:
        raise SystemExit(f"Unexpected placeholder count: {key}")
    text = text.replace(key, value)
output.write_text(text, encoding="utf-8")
print(f"Embedded {len(data)} bytes SHA-256 {hashlib.sha256(data).hexdigest()}")
