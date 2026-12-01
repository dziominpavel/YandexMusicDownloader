# Tasks

## 1. Сбой обновления виден пользователю

- [x] 1.1 Добавить в `src/internal/update` маркер сбоя: `FailureMarker` (`.update-failed`), `WriteFailure(install, text)` (атомарно), `ReadFailure(install)` и `RemoveFailure(install)` — чтение файл не удаляет, удаление отдельным вызовом после показа. В `src/internal/ui/app_update.go` `logUpdateFailure` читает маркер, пишет строку `обновление не удалось: …` в журнал окна и удаляет его. Проверить `cd src && go test ./internal/update -run TestFailureMarker` и `cd src && go test ./internal/ui -run TestStartupLogsUpdateFailure`.
- [x] 1.2 В `RunSwapMode` писать причину в маркер `<install>/.update-failed`; строку в `<install>/app.log` пишет само приложение при старте (`a.log`), чтобы в журнале не было двух одинаковых записей. Проверить `cd src && go test ./internal/update -run TestSwapModeLogsFailure` и `cd src && go test ./internal/ui -run TestStartupLogsUpdateFailure`.
- [x] 1.3 При сбое до первого переименования (неверные аргументы, чужой состав каталога) запускать `<install>/app.exe`, если файл существует, чтобы окно вернулось на прежней сборке. Проверить `cd src && go test ./internal/update -run TestSwapModeRelaunchesOldBuild`.

## 2. Целостность архива

- [x] 2.1 Разобрать поле `digest` ассета в `update.Release.Digest`; пустое значение или алгоритм не `sha256` — ошибка проверки «в релизе нет контрольной суммы», обновление не предлагается. Проверить `cd src && go test ./internal/update -run TestReleaseDigest`.
- [x] 2.2 `DownloadZip` считать `sha256` потоково через `io.MultiWriter` и возвращать фактическую сумму вместе с ошибкой; в память архив не читать. Проверить `cd src && go test ./internal/update -run TestDownloadDigest`.
- [x] 2.3 В `App.ApplyUpdate` сверять фактическую сумму с `Release.Digest` до `ExtractBinaries`; при несовпадении вернуть текст ошибки, не распаковывать архив и убрать временный каталог. Проверить `cd src && go test ./internal/ui -run TestApplyUpdateChecksumMismatch`.

## 3. Ожидание освобождения файлов

- [x] 3.1 Поднять `swapRetryLimit` с 2 до 15 секунд, паузу оставить 50 мс. Проверить `cd src && go test ./internal/update -run TestSwapWaitShortLock`: файл занят ~300 мс, подмена успевает и завершается без отката.

## 4. Отмена и устаревшие ответы

- [x] 4.1 В `src/frontend/dist/app.js` ввести поколение запроса `updateGen`: нажатие увеличивает его, обработчики ответа и `endUpdateRequest` сравнивают своё число и выходят, если оно устарело. Проверить `node tests/settings_check.js` — сценарий «поздний ответ отменённого запроса не меняет секцию».
- [x] 4.2 Закрытие настроек должно отменять и проверку, и скачивание: `CancelUpdate` вызывается при любом незавершённом запросе, поколение увеличивается до отмены. Проверить `node tests/settings_check.js` — сценарий «закрытие во время скачивания».

## 5. Интеграционные проверки

- [x] 5.1 Прогнать `cd src && go test ./...`, `go vet ./...`, `go build ./...`, `node tests/settings_check.js`, `node tests/queue_check.js`, `openspec validate --all`. Убедиться, что файл `version` не изменился и в `src/go.mod` нет новой зависимости.
- [x] 5.2 Добавить пользовательский пункт в блок `**Исправлено**` секции `## [Unreleased]` файла `CHANGELOG.md` (одна строка, не длиннее 140 символов, без символа `` ` ``, выше первой строки `###`) и инженерный пункт под `### Исправлено`. Проверить `python scripts/check-version.py` (exit 0).

## Workflow follow-up

- После ревью архивировать change: дельта `app-self-update` переносится в основной спек.
- Отдельным релизом по `docs/versioning.md` опубликовать сборку; номер в `version` этим change не меняется.
