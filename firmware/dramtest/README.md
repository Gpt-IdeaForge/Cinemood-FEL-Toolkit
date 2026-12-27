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
