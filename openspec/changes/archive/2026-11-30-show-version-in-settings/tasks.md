# Tasks

## 1. Единый источник версии в Go

- [x] 1.1 Добавить в `src/internal/ui/app.go` переменную `BuildVersion`, функцию `appVersion()` (пусто → «сборка без версии») и публичный метод `AppVersion() string`; перевести `buildSummary()` на `appVersion()` и убрать неиспользуемый импорт `runtime/debug`; проверить `cd src && go build ./...`.
- [x] 1.2 Добавить табличный тест `TestAppVersion` без `t.Parallel()` с восстановлением `BuildVersion` через `t.Cleanup`, а также проверить, что `buildSummary()` содержит ту же версию; проверить `cd src && go test ./internal/ui -run 'TestAppVersion|TestBuildSummary'`.

## 2. Вшивание версии при сборке

- [x] 2.1 Дополнить `-ldflags` в `scripts/build-windows.ps1` флагом `-X=yamdl/internal/ui.BuildVersion=$version`, сохранив `-H=windowsgui`; источник — уже читаемый файл `version`, `go-winres` и `pack-zip.ps1` не трогать; проверить сборку `build.bat` и наличие версии из `version` в шапке `app.log` после запуска exe.

## 3. Версия в окне настроек

- [x] 3.1 Добавить в `src/frontend/dist/index.html` секцию «О приложении» с подписью «Версия приложения» и readonly-элементом `#appVersion`, а в `app.css` — стиль значения; проверить, что секция не ломает сетку при минимальном размере окна (`node tests/settings_check.js`).
- [x] 3.2 В `openSettings()` запрашивать `app().AppVersion()` и выводить результат, при отказе биндинга или пустом ответе показывать «сборка без версии»; не включать значение в `Settings` и в сравнение изменений формы; проверить `node tests/settings_check.js` на сценариях версии и fallback.

## 4. Документация

- [x] 4.1 Добавить пользовательский пункт в блок `**Добавлено**` секции `## [Unreleased]` CHANGELOG.md и инженерный пункт под `### Добавлено` с описанием `-X`, биндинга и тестов; проверить `python scripts/check-version.py` (exit 0) и неизменность файла `version`.

## 5. Интеграционные проверки

- [x] 5.1 Прогнать `cd src && go test ./...`, `go vet ./...`, `go build ./...`, `node tests/settings_check.js`, `node tests/queue_check.js`, `openspec validate --all`; убедиться, что версия в настройках, в шапке лога и в файле `version` совпадают, а новых зависимостей нет.

## 6. Версия на главном экране

- [x] 6.1 Добавить в `src/frontend/dist/index.html` компактный бейдж `#appVersionBadge` в правом нижнем углу и стили в `app.css` (приглушённый цвет, `z-index` ниже оверлеев, `pointer-events: none`); проверить, что бейдж не влияет на сетку и фокус (`node tests/settings_check.js`).
- [x] 6.2 Заполнять бейдж тем же `AppVersion()` при запуске (`v<версия>` либо «сборка без версии»), добавить сценарии в `tests/settings_check.js` и проверить их; проверить `node tests/settings_check.js`.

## Workflow follow-up

- После ревью архивировать change: дельты `app-settings` и `desktop-app` перенесутся в основные спеки.
- Отдельным релизом по `docs/versioning.md` (`release.ps1 -Prepare` → сборка → `release.ps1`) обновить витрину; номер в `version` меняется только в момент релиза.
