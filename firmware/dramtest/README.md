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
