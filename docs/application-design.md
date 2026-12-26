# Application design / Концепция приложения

Status: connection and all three power operations confirmed by the user on real hardware in v0.1.5. v0.2.0 adds separate power-monitoring and experimental read-only SD diagnostic screens. / Статус: подключение и все три операции управления питанием подтверждены пользователем на реальном устройстве в v0.1.5. v0.2.0 добавляет отдельные экраны мониторинга и экспериментальной диагностики SD только на чтение.

## Product goals / Цели

| English | Русский |
|---|---|
| Portable Windows x64 executable; no separate runtime or console utilities for ordinary use. | Портативный EXE для Windows x64; при обычном использовании не нужны отдельные среды выполнения и консольные утилиты. |
| Windows USB driver setup is a separate prerequisite; show a guide when missing. ADB support is optional for entry into FEL. | USB-драйвер Windows — отдельный подготовительный шаг; при отсутствии показывать инструкцию. ADB — дополнительный способ входа в FEL. |
| Connection wizard, then operations menu with dedicated tool screens. | Мастер подключения, затем меню операций с отдельными экранами инструментов. |
| English/Russian switch in top-right, without restart; apply it to messages and instructions as well. | Переключатель EN/RU справа вверху, без перезапуска, включая сообщения и инструкции. |
| Persistent device status on both screens; recover gracefully from disconnect/reconnect. | Статус устройства на обоих экранах, корректная обработка отключения и подключения. |
| IdeaForge identity in the footer; clearly labeled acknowledgement of ChatGPT assistance, without implying endorsement or a brand partnership. | Логотип IdeaForge внизу; отдельное нейтральное указание на помощь ChatGPT, без впечатления официального партнёрства или одобрения. |

User-supplied footer artwork links to the IdeaForge profile and ChatGPT website. The application is independent and does not imply endorsement. / Предоставленные пользователем логотипы внизу ведут на профиль IdeaForge и сайт ChatGPT. Приложение независимое и не подразумевает официального одобрения.

Language and toolkit: **Go + native Win32 / WinUSB**. The first screen presents the status at the top and contextual guidance below, with clickable links, an En / Ru toggle and Next as the only main action. / Первый экран показывает статус сверху, рекомендации ниже, кликабельные ссылки, переключатель En / Ru и единственную основную кнопку «Далее». The initial version implements FEL VERSION directly; no separate utilities or runtime are needed. / Язык и стек: **Go + Win32 / WinUSB**. Первая версия реализует FEL VERSION напрямую, без отдельных утилит или среды выполнения.

## Screen 1 — Connection / Экран 1 — Подключение

Continuously detect device changes, without automatically rebooting or installing drivers. / Автоматически отслеживать изменения USB-устройств, не перезагружая кубик и не устанавливая драйвер без команды пользователя.

| Detected state / Состояние | Contextual actions and hints / Действия и рекомендации |
|---|---|
| Not connected / Не подключено | Connect USB, check cable, show physical FEL entry steps. / Подключить USB, проверить кабель, показать вход в FEL кнопками. |
| ADB unauthorized/offline / ADB без авторизации или offline | Enable reboot and explain authorization/connectivity; never bypass authorization. / Кнопка перезагрузки доступна; показать рекомендации по авторизации и подключению, не обходить авторизацию. |
| ADB connected / ADB подключён | Reboot to FEL (`efex`, verified on PC_USER) without model or vendor filtering. Power off and ordinary reboot are planned. / Перейти в FEL (`efex`, проверено на PC_USER) без фильтрации модели или производителя. Выключение и обычная перезагрузка запланированы. |
| FEL USB ID detected, driver missing or access blocked / FEL обнаружен, драйвер отсутствует или нет доступа | Show driver status, Windows hardware ID, open driver guide; recheck automatically. / Показать статус драйвера и USB ID, открыть инструкцию; автоматически повторять проверку. |
| FEL responsive, unsupported chip / FEL отвечает, но процессор не поддерживается | Display chip and explain incompatibility. Do not dispatch board-specific commands. / Показать процессор, объяснить несовместимость, не отправлять команды к плате. |
| Verified A33 FEL session / FEL A33 проверен | Show processor, USB identity and status; enable **Next / Далее**. Explicitly confirm CINEMOOD board support before using a board-specific payload. / Показать процессор, USB ID и статус; открыть «Далее». Перед загрузкой кода для конкретной платы убедиться в её совместимости. |
| Multiple devices / Несколько устройств | Require explicit target selection. Do not act on an ambiguous target. / Потребовать выбор устройства. Не выполнять операции при неоднозначной цели. |

**Next / Далее** is disabled unless the selected FEL session responds to a supported chip identification request. No card needs to be present to reach this state; storage operations must separately verify card readiness.

**Preview scope:** USB-level ADB detection and user-confirmed ADB reboot without a model filter via either native WinUSB ADB or an existing local ADB server. Multiple FEL devices must be disconnected until a selector is added. A33 detection does not verify the CINEMOOD board. / **Ограничения preview:** определяется USB-интерфейс ADB; доступна перезагрузка ADB-устройства после подтверждения пользователя без фильтрации модели через собственный WinUSB-транспорт ADB или уже запущенный локальный ADB-сервер. При нескольких FEL-устройствах пока нужно отключить лишние. Проверка A33 не подтверждает модель платы CINEMOOD.

## Screen 2 — Operations / Экран 2 — Операции

The preview implements power monitoring, PMIC shutdown, A33 watchdog reset and a read-only SD diagnostic with card registers, three test sectors, boot0 checksum and read-speed estimates, plus an experimental SRAM-only USB Mass Storage gadget (read-only). / В preview реализованы мониторинг питания, выключение PMIC, сброс A33 через watchdog и проверка SD только на чтение: регистры карты, три сектора, сумма boot0 и оценка скорости чтения; экспериментальный USB Mass Storage из SRAM только для чтения.

Keep the connection status, selected device, processor, and storage readiness visible. Show the real current mode (FEL or a verified temporary helper/USB Mass Storage); do not retain a stale FEL indicator after a mode change.

Сохранять панель подключения, выбранного устройства, процессора и доступности памяти. Показывать реальный текущий режим (FEL либо проверенный временный помощник/USB Mass Storage), а не устаревший индикатор FEL.

Planned actions / Запланированные действия:

- **Save image / Сохранить образ** — raw IMG/IMA backup; progress, speed, bytes transferred, errors, estimated remaining time, optional verification/hash.
- **Restore image / Восстановить образ** — IMG/IMA, later streamed IMZ support; capacity validation and deliberate destructive-operation confirmation.
- **Connect as USB disk / Подключить как USB-диск** — export the identified internal SD in read-only mode first; writable export must be explicitly requested and guarded.
- **Card diagnostics / Диагностика карты** — identification, capacity, read-only sector test and error details.
- **Battery diagnostics / Диагностика аккумуляторов** — voltage, current, estimated state of charge with validity indicator (basic monitoring implemented / базовый мониторинг реализован).
- **Reboot / Перезагрузить**, **Power off / Выключить**, **Back / Назад** — implemented for verified A33 FEL; PMIC ID checked before shutdown. / Реализованы для проверенного A33 FEL; перед выключением проверяется ID PMIC.

Keep progress status and diagnostics visible during work; prevent simultaneous conflicting operations. Never indicate success for an incomplete transfer. Support cancellation at safe boundaries; explain that interrupted restore may leave the card unbootable. / Показывать реальный прогресс и ошибки, блокировать конфликтующие операции, обеспечивать безопасную отмену, предупреждать о незагрузочной карте при прерванном восстановлении.

## Backend and safety / Серверная часть и безопасность

- The initial transport is FEL (USB BootROM). A board-specific RAM payload, after verification on real hardware, may provide efficient storage access via a second USB identity. FEL alone is not a storage protocol.
- Начальный транспорт — FEL (USB BootROM). Проверенный на реальном железе код в RAM может предоставить быстрый доступ к карте через другой USB-режим. FEL сам по себе не является дисковым протоколом.
- Establish read-only end-to-end backup on a spare card first. Verify exact capacity, stable target identity, expected data and hashes; do not identify a disk by drive letter alone.
- Сначала проверить полное чтение запасной карты. Сверять объём, устойчивую идентификацию устройства, данные и контрольные суммы; не определять целевой диск только по букве.
- Restoration and writable mass storage remain disabled until separately tested. Require a verified target, matching capacity, exclusive access, dismount/lock as appropriate, explicit confirmation and a documented error policy. Never automatically format, initialize, erase, or write to a generic Windows disk.
- Восстановление и доступ на запись остаются недоступны до отдельных испытаний. Требуются проверка цели, объёма, эксклюзивный доступ, размонтирование/блокировка при необходимости, явное подтверждение и понятная политика ошибок. Никакого автоматического форматирования или записи на произвольный диск Windows.
- No proprietary firmware images, personal dumps, serial numbers, or user logs are bundled. Third-party components retain their upstream licensing and notices. / Не включать проприетарные прошивки, личные дампы, серийные номера и логи. Соблюдать лицензии сторонних компонентов.

## Milestones / Этапы

- [x] Three FEL entry methods tested on the target CINEMOOD IVI / Три метода входа проверены.
- [x] Windows preparation guide / Инструкция для Windows.
- [x] Select language/toolkit, implement native connection screen and protocol tests / Выбрать стек, реализовать экран подключения и тесты протокола.
- [x] Connection and power operations tested by the user on physical Windows/CINEMOOD hardware (v0.1.5) / Подключение и управление питанием проверены пользователем на реальной системе Windows и CINEMOOD (v0.1.5).
- [x] Implement native SDHC/SDXC three-sector diagnostic and software-model tests / Реализовать диагностику трёх секторов SDHC/SDXC и тесты на программной модели.
- [x] Verify read-only access to all three test sectors with a good SD card on physical CINEMOOD IVI (v0.2.0) / Посекторное чтение всех трёх тестовых секторов исправной карты проверено на реальном CINEMOOD IVI (v0.2.0).
- [ ] Verify RAM-only boot and read-only USB storage on target hardware / Проверить загрузку из RAM и подключение диска только для чтения.
- [ ] Full backup, verification and error handling / Полное резервное копирование, верификация и обработка ошибок.
- [ ] Guarded restore using a disposable test card / Восстановление с защитными проверками на тестовой карте.
- [ ] Portable Windows release with bilingual GUI / Портативный релиз Windows с двуязычным интерфейсом.


Versioned EXE releases are published automatically after Windows tests, with SHA-256; previously published binaries are never overwritten. / После тестов Windows автоматически публикуется версионный EXE с SHA-256; ранее опубликованные файлы не перезаписываются.
