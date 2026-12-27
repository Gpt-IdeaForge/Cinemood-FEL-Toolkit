#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="${1:-out}"
mkdir -p "$out"
arm-none-eabi-gcc -mcpu=cortex-a7 -marm -mfloat-abi=soft -mno-unaligned-access -Os \
  -ffreestanding -fno-builtin -fno-stack-protector -fno-unwind-tables \
  -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wl,--gc-sections,--build-id=none,-T,dram.ld \
  start.S bench-icache.c -o "$out/bench-icache.elf"
test -z "$(arm-none-eabi-nm -u "$out/bench-icache.elf")"
arm-none-eabi-objcopy -O binary "$out/bench-icache.elf" "$out/Cinemood-DRAM-ICache.bin"
test "$(wc -c < "$out/Cinemood-DRAM-ICache.bin")" -le 4096
sha256sum "$out/Cinemood-DRAM-ICache.bin"
echo "ICACHE_PAYLOAD_BASE64=$(base64 -w0 "$out/Cinemood-DRAM-ICache.bin")"
