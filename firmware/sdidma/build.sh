#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out=$(mktemp -d); trap 'rm -rf "$out"' EXIT
arm-none-eabi-gcc -mcpu=cortex-a7 -mthumb -mfloat-abi=soft -mno-unaligned-access -Oz -ffreestanding -fno-builtin -fno-stack-protector -fno-unwind-tables -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib -Wall -Wextra -Werror -Wno-misleading-indentation -Wl,--gc-sections,--build-id=none,-T,sd.ld start.S idma.c -o "$out/sd.elf"
test -z "$(arm-none-eabi-nm -u "$out/sd.elf")"
arm-none-eabi-objcopy -O binary "$out/sd.elf" "$out/sd.bin"
python3 - "$out/sd.bin" <<'PY'
import base64,pathlib,sys
b=pathlib.Path(sys.argv[1]).read_bytes()
assert 32 <= len(b) <= 0x2700
pathlib.Path('../../internal/sd/idma.b64').write_text(base64.b64encode(b).decode()+'\n')
print(f'SD IDMA payload: {len(b)} bytes')
PY
