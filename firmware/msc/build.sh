#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${CC_ARM:=arm-none-eabi-gcc}"
: "${OBJCOPY_ARM:=arm-none-eabi-objcopy}"
: "${NM_ARM:=arm-none-eabi-nm}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
"$CC_ARM" -mcpu=cortex-a7 -marm -mfloat-abi=soft -Os -ffreestanding -fno-builtin -fno-stack-protector \
  -fno-unwind-tables -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wno-misleading-indentation -Wl,--gc-sections,--build-id=none,-T,mass.ld \
  start.S device.c scsi.c -o "$out/msc.elf"
test -z "$("$NM_ARM" -u "$out/msc.elf")"
"$OBJCOPY_ARM" -O binary "$out/msc.elf" "$out/msc.bin"
python3 - "$out/msc.bin" <<'PY'
import base64, pathlib, sys
data=pathlib.Path(sys.argv[1]).read_bytes()
assert 0<len(data)<=0x3000
pathlib.Path('../../internal/msc/payload.b64').write_text(base64.b64encode(data).decode()+'\n')
print(f'USB gadget firmware: {len(data)} bytes')
PY
