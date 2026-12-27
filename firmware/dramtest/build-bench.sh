#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="${1:-out}"
mkdir -p "$out"
arm-none-eabi-gcc -mcpu=cortex-a7 -marm -mfloat-abi=soft -mno-unaligned-access -Os \
  -ffreestanding -fno-builtin -fno-stack-protector -fno-unwind-tables \
  -fno-asynchronous-unwind-tables -ffunction-sections -fdata-sections -nostdlib \
  -Wall -Wextra -Werror -Wl,--gc-sections,--build-id=none,-T,dram.ld \
  start.S bench.c -o "$out/bench.elf"
test -z "$(arm-none-eabi-nm -u "$out/bench.elf")"
arm-none-eabi-objcopy -O binary "$out/bench.elf" "$out/Cinemood-DRAM-Bench.bin"
test "$(wc -c < "$out/Cinemood-DRAM-Bench.bin")" -le 4096
sha256sum "$out/Cinemood-DRAM-Bench.bin"
echo "BENCH_PAYLOAD_BASE64=$(base64 -w0 "$out/Cinemood-DRAM-Bench.bin")"
