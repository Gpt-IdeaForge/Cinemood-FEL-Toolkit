# Эксперимент DRAM — только для CINEMOOD IVI A33
Сборка не меняет EXE, не публикует релиз и не включается в основной toolkit.
Отдельный SRAM-модуль для конкретного подтверждённого профиля: DDR3 552 МГц,
ZQ 0x3BBB, ODT включён, CR 0x004318F4, 1 ГиБ. Не универсальный инициализатор A33.
MCTL/CCU настраиваются по известным параметрам. Настройки PMIC, USB, SD не меняются.
Внешние адреса DRAM не читаются и не записываются (кроме внутренних операций обучения PHY).
Проверка питания и FEL-профиля обязательна. Перед тестом убедитесь, что Android
не работает и загружен именно BootROM FEL. После частичной инициализации/ошибки
выключить устройство и войти в FEL заново, не повторять автоматически.
Состояние success означает лишь завершение инициализации, не тест памяти.
Источник алгоритма: U-Boot v2025.10,
[dram_sun8i_a33.c](https://github.com/u-boot/u-boot/blob/v2025.10/arch/arm/mach-sunxi/dram_sun8i_a33.c),
[clock_sun6i.c](https://github.com/u-boot/u-boot/blob/v2025.10/arch/arm/mach-sunxi/clock_sun6i.c).
Исходник helper — отдельно GPL-2.0-or-later, см. COPYING.

# DRAM experiment — CINEMOOD IVI A33 only
No EXE changes or release; not part of the main toolkit.
Standalone SRAM helper for the specific measured configuration: DDR3 552 MHz,
ZQ 0x3BBB, ODT enabled, CR 0x004318F4, 1 GiB. Not a generic A33 initializer.
Only MCTL and CCU are configured. No PMIC, USB, SD settings are changed.
No external DRAM addresses are read or written (except PHY's internal training operations).
Supply and FEL profile checks required. Ensure Android is not running and
only BootROM FEL is active. After partial init/failure, power off and enter FEL
again; never retry automatically. Success means initialization only, not a memory test.
Algorithm based on the U-Boot sources linked above. Helper separately licensed
GPL-2.0-or-later, see COPYING.

## Нативный тест памяти (этап 2)

После успешного `Cinemood-DRAM-Init.ps1 -Apply` без перезапуска, рядом с
`sunxi-fel.exe` запустить `Cinemood-DRAM-Bench.ps1` (проверка), затем
`Cinemood-DRAM-Bench.ps1 -Apply`. Остановить другие процессы FEL.
Модуль запускается из SRAM; скрипт сохраняет и проверяет восстановление SRAM.
Две области DRAM полностью перезаписываются: 0x48000000–0x4FFFFFFF (128 МиБ)
и 0x50000000–0x57FFFFFF (128 МиБ для копии). SD, PMIC и контроллер DRAM
не перенастраиваются. Тестирует два взаимно инверсных адресных шаблона, затем
копирование и проверку копии. Запись целой области предшествует проверке;
операции разбиты на блоки по 8 МиБ. Результат ограничен этими областями
и данным алгоритмом, это не полный тест 1 ГиБ.
Скорость без MMU/D-cache, скалярные 32-битные операции; чтение с проверкой
шаблона, копирование считает объём назначения, не сумму чтения и записи.
Используется ARM physical counter, CNTFRQ сверяется с монотонным таймером ПК;
если CNTFRQ не подтверждён, частота оценочная. Обмен USB исключён из
измеренных нативных интервалов. При ошибке не повторять автоматически;
при неподтверждённом возврате из EXEC требуется холодный перезапуск.
Встроенный бинарник проверяется SHA-256, исходник — bench.c.

## Native memory benchmark (stage 2)

After successful `Cinemood-DRAM-Init.ps1 -Apply` without reset, place
`Cinemood-DRAM-Bench.ps1` beside `sunxi-fel.exe`. Run the script first for
preflight, then with `-Apply`. Stop other FEL processes.
The module executes in SRAM; the script backs up and verifies SRAM restoration.
Two DRAM areas are overwritten: 0x48000000–0x4FFFFFFF (128 MiB source) and
0x50000000–0x57FFFFFF (128 MiB copy). SD, PMIC and DRAM controller settings
are not changed. Two complementary address-dependent patterns, then copy and
verify the copy. Writes to the whole area precede verification; operations are
split into 8 MiB blocks. This is a test of these ranges and algorithm, not a
full 1 GiB memory test.
Rates use uncached scalar 32-bit accesses with MMU/D-cache disabled; reads
include verification, copies count destination bytes, not total traffic.
ARM physical counter timing, CNTFRQ cross-checked against the host monotonic
clock; unconfirmed CNTFRQ means an estimated rate. USB transfers are excluded
from native intervals. Never retry automatically after an error; if EXEC
return is not confirmed, cold-cycle the device. Embedded binary verified using
SHA-256, source bench.c.

## Сравнение I-Cache (этап 2a)

Запустить готовый `Cinemood-DRAM-ICache.ps1` рядом с `sunxi-fel.exe` после
инициализации DRAM. Проверка без -Apply не меняет память, -Apply сравнивает
Baseline (без MMU/кешей) и I-Cache при подтверждённых 480 МГц. По умолчанию
32 МиБ плюс область копирования, -MiB 16/32/64/128, -Mode Both/Baseline/ICache.
SCTLR.I устанавливается только на время нативного блока, исходный SCTLR
проверяется после восстановления. Содержимое I-cache инвалидируется, а не
восстанавливается. MMU, D-cache, PMIC и контроллер DRAM не меняются.
Не применять незавершённый шаблон .ps1.in; готовый скрипт собирается из него и
ARM-бинарника. При неподтверждённом возврате из EXEC требуется холодный старт.
Скорость нативного доступа измеряется тем же способом, что в исходном тесте.

## I-cache comparison (stage 2a)

Run the generated `Cinemood-DRAM-ICache.ps1` beside `sunxi-fel.exe` after
DRAM initialization. Without -Apply, preflight changes no memory; -Apply compares
Baseline (MMU and caches off) and I-Cache at the verified 480 MHz. Default
32 MiB plus copy area, -MiB 16/32/64/128, -Mode Both/Baseline/ICache.
SCTLR.I is set only during each native block, original SCTLR is checked
after restoration. I-cache contents are invalidated, not restored.
MMU, D-cache, PMIC and DRAM controller are not changed. Do not execute the
unfinished .ps1.in template; ready script is generated from it and the ARM
binary. If EXEC return is not confirmed, cold-cycle the device.
Native timing uses the same method as the original test.

## I-Cache + MMU (этап 2b)

После успешной инициализации DRAM выполнить `Cinemood-DRAM-MMU.ps1`,
затем `Cinemood-DRAM-MMU.ps1 -Apply -ProbeOnly`. Только после успешного
зондирования и восстановления — `Cinemood-DRAM-MMU.ps1 -Apply`.
Сравниваются I-Cache и MMU+I-Cache при 480 МГц; D-cache выключен в обоих.
Таблица ARMv7 short-descriptor 16 КиБ, адрес 0x47FFC000, резервируется и
восстанавливается с проверкой SHA-256. Identity map: SRAM — Normal,
cacheable для инструкций; периферийные регистры — Strongly-ordered/XN;
таблица и области теста DRAM — Normal non-cacheable/XN; high vector ROM
исполняемая. Остальные секции отсутствуют. Все 4096 дескрипторов
проверяются до включения MMU. Допуск: измеренный профиль CPU/SCTLR,
TTBCR=0, privileged ARM SVC/SYS, IRQ/FIQ masked, стек в low SRAM.
Восстанавливаются SCTLR, TTBR0, TTBCR и DACR, сверяется CPSR control;
I-cache и TLB инвалидируются, их исходное содержимое не сохраняется.
При неподтверждённом возврате или восстановлении не повторять
автоматически, холодный перезапуск. Тестовые буферы перезаписываются.
-Mode Both/ICache/MMU, -MiB 16/32/64/128, по умолчанию 32.
MMU инициализируется только на время нативного блока, не глобально.
SD, PMIC и частоты не меняются. Тестирование на аппаратуре необходимо.

## I-cache + MMU (stage 2b)

After successful DRAM initialization run `Cinemood-DRAM-MMU.ps1`,
then `Cinemood-DRAM-MMU.ps1 -Apply -ProbeOnly`. Only after successful
probe and restoration run `Cinemood-DRAM-MMU.ps1 -Apply`.
Compares I-cache with MMU+I-cache at 480 MHz, D-cache off in both.
ARMv7 16 KiB short-descriptor translation table at 0x47FFC000 is backed up
and restored with SHA-256 verification. Identity map: SRAM Normal,
instruction-cacheable; peripherals Strongly-ordered/XN; table and test
DRAM Normal non-cacheable/XN; high vector ROM executable. Other sections
unmapped. All 4096 descriptors verified before enabling MMU.
Requires measured CPU/SCTLR profile, TTBCR=0, ARM privileged SVC/SYS,
IRQ/FIQ masked, low SRAM stack. SCTLR, TTBR0, TTBCR and DACR restored,
CPSR control checked; I-cache and TLB invalidated, not content-restored.
If native return or restoration cannot be confirmed, do not retry
automatically: cold power-cycle. Benchmark buffers overwritten.
-Mode Both/ICache/MMU, -MiB 16/32/64/128, default 32.
MMU enabled only during each native block, not globally.
No SD, PMIC or clock changes. Hardware validation required.


## D-cache V3 (этап 2c) — проверено на аппаратуре, 27.12.2026

**V3 — зафиксированная проверенная версия эксперимента DRAM.** Готовый
скрипт [Cinemood-DRAM-DCache-V3.ps1](Cinemood-DRAM-DCache-V3.ps1)
содержит проверенный ARM-модуль, исходники — `bench-dcache-v3.c`,
`entry-v3.S`, `bench-dcache-v3.ld`. Встроенный бинарник: 3736 байт,
SHA-256 `5d5b0f37360ad3aa45801f441609a218cff10fa39bfa38d758a41c6b55317017`.
Файл оставлен побайтово неизменным после аппаратных испытаний; начальный
комментарий «untested on hardware» относится к моменту исходной сборки.

После успешной инициализации DRAM в той же сессии FEL:
```powershell
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -ProbeOnly
```
Если диагностика сообщает SMP=False, при явном согласии на сохранение
ACTLR.SMP до сброса:
```powershell
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -EnableSmp -ProbeOnly
```
Только после успешного зондирования, без перезапуска, выполнить:
```powershell
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -Mode All -MiB 32
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -Mode All -MiB 128
```
При неподтверждённом возврате из EXEC или ошибке восстановления —
прекратить эксперимент, холодный перезапуск, не повторять автоматически.

На тестовом CINEMOOD IVI: Cortex-A7 480 МГц, L1I/L1D по 32 КиБ,
L2 512 КиБ. ACTLR успешно изменён с 0x00006000 на 0x00006040.
Двухуровневая таблица MMU разделяет атрибуты кода, стека и данных;
IRQ/FIQ маскируются на время нативного вызова. Уникальные шаблоны,
предварительное заполнение и проверка через NC исключают совпадение
с данными предыдущего режима. Пройдены все проверки на 32 и 128 МиБ,
включая запись, копирование и независимую проверку через NC.
Подтверждены восстановление SCTLR/регистров трансляции, CPSR control,
таблиц и SRAM, возврат в FEL. ACTLR.SMP при явном включении сохраняется
до сброса. SD и PMIC не менялись.

| MMU+I+D, МиБ/с | 32 МиБ | 128 МиБ |
|---|---:|---:|
| Запись с очисткой кеша | 453,16 | 455,24 |
| Чтение с проверкой | 198,28 | 199,17 |
| Копирование с очисткой кеша | 409,39 | 411,19 |
| Чтение XOR | 433,67 | 435,65 |
| Прогретый тест 8 КиБ | 606,56 | 609,39 |

Прогретый кеш ускорил чтение относительно NC в 35,83 раза в обоих
прогонах. Замеры нативные, без USB; CNTFRQ=0, частота таймера оценена
по монотонным часам ПК (23 957 842 и 24 067 264 Гц). Копирование
учитывает байты назначения. Две области по 128 МиБ, 0x48000000–0x4FFFFFFF
и 0x50000000–0x57FFFFFF, проверены; это не полный тест 1 ГиБ.
Приоритет дальнейшей разработки — USB Mass Storage и SD, а не повышение
частоты CPU или оптимизация RAM. В основной toolkit V3 не интегрирована.

## D-cache V3 (stage 2c) — hardware validated, 2026-12-27

**V3 is the validated baseline of the DRAM experiment.** The ready-to-run
script [Cinemood-DRAM-DCache-V3.ps1](Cinemood-DRAM-DCache-V3.ps1)
contains the tested ARM module; sources: `bench-dcache-v3.c`,
`entry-v3.S`, `bench-dcache-v3.ld`. Embedded binary: 3736 bytes,
SHA-256 `5d5b0f37360ad3aa45801f441609a218cff10fa39bfa38d758a41c6b55317017`.
The file is byte-for-byte unchanged after hardware validation; the initial
“untested on hardware” comment refers to the original build time.

After successful DRAM initialization in the same FEL session:
```powershell
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -ProbeOnly
```
If diagnostics report SMP=False, with explicit acceptance that ACTLR.SMP
will remain enabled until reset:
```powershell
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -EnableSmp -ProbeOnly
```
Only after successful probing, without resetting, run:
```powershell
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -Mode All -MiB 32
.\Cinemood-DRAM-DCache-V3.ps1 -Apply -Mode All -MiB 128
```
If EXEC return or restoration is not confirmed, stop the experiment,
cold-cycle the device, and do not retry automatically.

On the test CINEMOOD IVI: Cortex-A7 at 480 MHz, L1I/L1D 32 KiB each,
L2 512 KiB. ACTLR successfully changed from 0x00006000 to 0x00006040.
Two-level MMU translation separates code, stack and data attributes;
IRQ/FIQ are masked during the native call. Distinct patterns, poisoning
and NC verification avoid matches with previous-mode data. All checks
passed at 32 and 128 MiB, including writes, copies and independent NC
verification. SCTLR/translation registers, CPSR control, tables and SRAM
restoration and return to FEL were confirmed. When explicitly enabled,
ACTLR.SMP remains set until reset. SD and PMIC settings were not changed.

| MMU+I+D, MiB/s | 32 MiB | 128 MiB |
|---|---:|---:|
| Write including cache clean | 453.16 | 455.24 |
| Read/verify | 198.28 | 199.17 |
| Copy including cache clean | 409.39 | 411.19 |
| Raw XOR read | 433.67 | 435.65 |
| Warm 8 KiB test | 606.56 | 609.39 |

Warm-cache reads were 35.83 times faster than NC in both runs. Native
timings exclude USB; CNTFRQ=0, timer frequency estimated from the host
monotonic clock (23,957,842 and 24,067,264 Hz). Copy rates count destination
bytes. Two 128 MiB areas, 0x48000000–0x4FFFFFFF and 0x50000000–0x57FFFFFF,
were verified; this is not a full 1 GiB memory test.
Next development priority is USB Mass Storage and SD, not CPU clock
increases or RAM optimization. V3 is not integrated into the main toolkit.
