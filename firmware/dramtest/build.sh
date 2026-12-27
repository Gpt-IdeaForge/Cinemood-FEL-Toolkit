#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="${1:-out}"
mkdir -p "$out"
arm-none-eabi-gcc -mcpu=cortex-a7 -marm -mfloat-abi=soft -mno-unaligned-access -Os \
  -ffreestanding -fno-builtin -fno-stack-protector -fno-unwind-tables \
  -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wl,--gc-sections,--build-id=none,-T,dram.ld \
  start.S dram.c -o "$out/dram.elf"
test -z "$(arm-none-eabi-nm -u "$out/dram.elf")"
arm-none-eabi-objcopy -O binary "$out/dram.elf" "$out/Cinemood-DRAM-Init.bin"
test "$(wc -c < "$out/Cinemood-DRAM-Init.bin")" -le 4096
sha256sum "$out/Cinemood-DRAM-Init.bin"
echo "DRAM_PAYLOAD_BASE64=$(base64 -w0 "$out/Cinemood-DRAM-Init.bin")"
