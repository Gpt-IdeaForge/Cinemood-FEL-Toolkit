#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
arm-none-eabi-gcc -mcpu=cortex-a7 -mthumb -mfloat-abi=soft -mno-unaligned-access -Oz -flto -fno-inline-functions-called-once -ffreestanding -fno-builtin -fno-stack-protector \
  -fno-unwind-tables -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wno-misleading-indentation -Wl,--gc-sections,--build-id=none,-T,../usbtest/usb.ld \
  ../usbtest/start.S device.c ../usbtest/keyhold.c ../usbtest/cache.c -o "$out/bulk.elf"
test -z "$(arm-none-eabi-nm -u "$out/bulk.elf")"
arm-none-eabi-objcopy -O binary "$out/bulk.elf" "$out/bulk.bin"
python3 - "$out/bulk.bin" <<'PY'
import base64,pathlib,sys
data=pathlib.Path(sys.argv[1]).read_bytes()
assert 32<=len(data)<=0x3000
pathlib.Path('../../internal/usbtest/bulk.b64').write_text(base64.b64encode(data).decode()+'\n')
print(f'USB Bulk benchmark payload: {len(data)} bytes')
PY
