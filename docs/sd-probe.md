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
