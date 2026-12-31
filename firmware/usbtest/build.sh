#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
arm-none-eabi-gcc -DCFT_TERMINAL_MSC -mcpu=cortex-a7 -mthumb -mfloat-abi=soft -mno-unaligned-access -Oz -flto -fno-inline-functions-called-once -ffreestanding -fno-builtin -fno-stack-protector \
  -fno-unwind-tables -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wno-misleading-indentation -Wl,--gc-sections,--build-id=none,-T,usb.ld \
  start.S device.c bot.c keyhold.c ramdisk.c cache.c -o "$out/usb.elf"
test -z "$(arm-none-eabi-nm -u "$out/usb.elf")"
arm-none-eabi-objcopy -O binary "$out/usb.elf" "$out/usb.bin"
python3 - "$out/usb.bin" <<'PY'
import base64,pathlib,sys
data=pathlib.Path(sys.argv[1]).read_bytes()
assert 0<len(data)<=0x3000
pathlib.Path('../../internal/usbtest/payload.b64').write_text(base64.b64encode(data).decode()+'\n')
print(f'USB RAM disk payload: {len(data)} bytes')
PY

# Separate SD gadget, with explicit writable session flag and no RAM formatting.
arm-none-eabi-gcc -DCFT_TERMINAL_MSC -DCFT_SD_MSC -mcpu=cortex-a7 -mthumb -mfloat-abi=soft -mno-unaligned-access -Oz -flto -fno-inline-functions-called-once -ffreestanding -fno-builtin -fno-stack-protector \
  -fno-unwind-tables -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wno-misleading-indentation -Wl,--gc-sections,--build-id=none,-T,usb.ld \
  start.S device.c bot.c keyhold.c cache.c sdmedia.c -Wl,-Map,"$out/sdmsc.map" -o "$out/sdmsc.elf" || { grep -E "__bss_(start|end)|^\.text |^\.data |^\.bss " "$out/sdmsc.map" || true; exit 1; }
test -z "$(arm-none-eabi-nm -u "$out/sdmsc.elf")"
arm-none-eabi-objcopy -O binary "$out/sdmsc.elf" "$out/sdmsc.bin"
python3 - "$out/sdmsc.bin" <<'PY2'
import base64,pathlib,sys
data=pathlib.Path(sys.argv[1]).read_bytes()
assert 0<len(data)<=0x3000
pathlib.Path('../../internal/usbtest/sdmsc.b64').write_text(base64.b64encode(data).decode()+'\n')
print(f'USB SD payload: {len(data)} bytes')
PY2
