# A33 SD diagnostic helper / Диагностический код SD для A33

Source / исходник: [sd-probe.S](sd-probe.S). A32, ARMv7-A, no relocations.
The assembled .text is embedded as base64 in internal/sd/probe.b64.
Собранная секция .text встроена в internal/sd/probe.b64 в base64.
Entry / вход: 0x2000, result / результат: 0x2600..0x26ff, sectors / секторы: 0x2700..0x2cff.
The host verifies and restores the entire 0x2000..0x2cff region on a healthy FEL session.
Хост проверяет и восстанавливает всю область 0x2000..0x2cff при исправном FEL-сеансе.

Rebuild using an ARMv7-A GNU/LLVM assembler and extract .text without relocations. The helper is position independent within the fixed SRAM layout.
Собирается ассемблером GNU/LLVM для ARMv7-A; извлекается .text без релокаций.

Run / запуск проверки: `python docs/test_sd_probe.py`.
This instruction-level model checks the embedded binary's command allowlist, success, timeout and partial-read paths, not electrical or hardware behavior.
Модель проверяет команды встроенного бинарного кода, успешное чтение, тайм-ауты и частичное чтение; не моделирует электрические характеристики или реальное устройство.

## Extended diagnostics / Расширенная диагностика (v0.2.2)

[sd-detail.S](sd-detail.S), embedded / встроен: `internal/sd/detail.b64`. Same SRAM layout / та же область SRAM. Configuration / конфигурация: 0x26c0, four little-endian words / четыре слова LE: mode, RCA, LBA, length.

Mode 0: CMD13, ACMD51 (SCR), ACMD13 (SD Status). Mode 1: bounded read-only sequential CMD17 with additive sum (up to 2 MiB). Mode 2: ACMD6, temporary 4-bit bus on card and controller. No writes or erases. / Режим 0: параметры карты; режим 1: последовательное чтение CMD17 с суммой до 2 МиБ; режим 2: временная 4-битная шина карты и контроллера. Без записи и стирания данных.

Host validates boot0 header length and additive checksum (stamp 0x5F0A6C39), compares two read-speed samples, restores SRAM and controller state on healthy FEL. The next card initialization resets card protocol state. / Хост проверяет длину boot0 и аддитивную сумму (штамп 0x5F0A6C39), сравнивает два измерения скорости, восстанавливает SRAM и контроллер при исправном FEL. Следующая инициализация карты сбрасывает состояние протокола.

Run / запуск проверки: `python docs/test_sd_detail.py`. Model tests verify the embedded code; hardware verification is pending. / Модель проверяет встроенный код; проверка на реальной плате ещё требуется.

### v0.2.3 timing and validation / Измерение времени и проверка

BootROM can acknowledge EXECUTE before the helper finishes. Measure until the verified result has been read, not only the EXEC status. First sector of mode 1 is copied to SRAM 0x2900 for comparison with the initial probe CRC32. Benchmark starts at LBA 0 and rejects above-bus-limit rates. / BootROM может подтвердить EXECUTE раньше окончания работы помощника. Измеряется время до чтения подтверждённого результата, а не только статуса EXEC. Первый сектор режима 1 копируется в SRAM 0x2900 для сравнения с CRC32 первоначального чтения. Тест начинается с LBA 0, скорости выше предела шины отклоняются.

### v0.3.3 SD timing and bus-width matrix / Матрица режимов SD

Additional native modes 3/4: plain CMD6 check/switch function group 1, function 1 (High Speed), returning a 64-byte status block. Mode 5: ACMD6 returns to a 1-bit bus. CMD6 is attempted only when CSD/SCR advertise switching; its support and selection fields are checked before permitting High Speed. / Дополнительные режимы 3/4: обычный CMD6 check/switch (группа 1, функция 1, High Speed), возвращает 64 байта статуса. Режим 5: ACMD6 возвращает шину в 1 бит. Поддержка и выбор функции проверяются.

Default Speed: 400 kHz, 12/24/25 MHz; High Speed: 12/24/25/50 MHz. Test both supported bus widths. 25/50 MHz use PLL_PERIPH (600 MHz) with old-mode dividers; no PLL retuning. Source: Allwinner A33 User Manual rev 1.1, pp. 42, 58; legacy sunxi clock phase settings from U-Boot's 2015 MMC clock-delay fix. Register readback is a calculated nominal frequency, not an oscilloscope measurement. / Default Speed: 400 кГц, 12/24/25 МГц; High Speed: 12/24/25/50 МГц. Обе поддерживаемые ширины. 25/50 МГц — PLL_PERIPH (600 МГц), старый режим делителей; PLL не перенастраивается. Источник: руководство A33 rev 1.1, стр. 42, 58 и исправление задержек MMC U-Boot 2015. Частота рассчитана по регистрам, не измерена осциллографом.

Card timing/width are volatile until the next SD initialization. UHS/DDR and 1.8 V signaling are not attempted; no SD data writes. / Режим карты временный до следующей инициализации SD; UHS/DDR и переход на 1,8 В не выполняются, записи данных нет.
