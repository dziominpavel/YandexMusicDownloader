# Tasks

## 1. Длительность локального файла в индексе

- [x] 1.1 Добавить `DurationMs int64` в `tagread.Tags` и определять длительность через `mtag.Open` + `AudioProperties()` со стилем `AudioPropertiesAverage` для `.mp3`, `.flac`, `.m4a` (ошибку чтения игнорировать, значение 0); проверить юнит-тестом на фикстурах (например, `src/internal/tagger/testdata`) и прогоном `go test ./internal/tagread ./internal/tagger`.
- [x] 1.2 Добавить `DurationMs int64` в `library.Entry`, заполнять его в `readEntry` из тегов и поднять `cacheVersion` 2 → 3; проверить `go test ./internal/library`, включая пересборку кэша старой версии и сохранение длительности в новом кэше.

## 2. Длительность трека с сервиса

- [x] 2.1 Разбирать `durationMs` в `downloader.searchResponse` и переносить в `downloader.Track.DurationMs`; проверить тестом `SearchTracks` на `httptest`-ответе с `durationMs` и прогоном `go test ./internal/downloader`.

## 3. Журнал версии 3

- [x] 3.1 Перевести журнал на версию 3: `journalVersion = 3`, ключ `declined` → `ignored`, тип `Declined` → `Ignored` (`ignored_at`, `duration_ms`), `DeclinedItem` → `IgnoredItem`, методы `Decline`/`IsDeclined`/`Undecline`/`DeclinedList` → `Ignore`/`IsIgnored`/`Unignore`/`IgnoredList`; проверить `go test ./internal/quality` после обновления тестов журнала.
- [x] 3.2 Реализовать миграцию в v3: v2-журнал с `declined` конвертируется в `ignored` с `DurationMs = 0`, v1 проходит существующую `migrateV1` и ту же конвертацию, результат сразу сохраняется; проверить тестами миграции v1 → v3, v2 → v3 и повторной загрузкой файла.
- [x] 3.3 Реализовать отпечаток кандидата: константа `DurationTolerance = 3 * time.Second`, `IsIgnored(path, trackID, durationMs)` сравнивает ID и длительность (пустая сохранённая или неизвестная текущая длина — совпадение по ID); проверить тестами: тот же ID и та же длина — игнор, та же длина ±3 с — игнор, длина отличается больше чем на 3 с — не игнор, старая запись без длины — игнор.

## 4. Проверка, список найденного и отпечаток длительности

- [x] 4.1 Добавить `MatchedDurationMs` в `quality.Entry`, `DurationMs` в `Candidate` (из `library.Entry.DurationMs`), `LocalDurationMs`/`MatchedDurationMs` в `FoundItem`; в `searchEntry` сохранять длительность найденного трека; проверить `go test ./internal/quality`.
- [x] 4.2 В `Pending()` вычислять расхождение длин (порог 3 с) и ставить `Selected = Exact && !mismatch`; проверить тестом: совпадение 100% с длиной 2:44 против 4:10 не предвыбрано, при совпадающих длинах предвыбрано как раньше.
- [x] 4.3 В `Checker.Check` и `searchCandidate` использовать `IsIgnored` с длительностью кандидата: одинаковые данные — кандидат пропускается, изменившаяся длина — кандидат снова проверяется и предлагается; сортировку кандидатов в `searchCandidate` изменить так, чтобы совпадающие или неизвестные длины шли раньше расходящихся; проверить тестами `TestCheckerRechecksIgnoredLossless`, `TestCheckerReoffersWhenDurationChanged`, `TestCheckerPrefersMatchingDuration`.

## 5. Бэкенд окна и настроек

- [x] 5.1 Переименовать биндинги и типы: `App.RejectFound` → `IgnoreFound`, `App.UndoReject` → `UndoIgnore`, `QualityRejected` → `QualityIgnored`, `QualityStatusView`/`declineFound` → `ignoreFound`; в записи игнора сохранять `MatchedDurationMs`, при возврате восстанавливать `Entry.MatchedDurationMs`; проверить `go test ./internal/ui`.
- [x] 5.2 Обновить логи на `[ignore] … — больше не предлагать` и `[ignore] … — возвращено`; проверить тестами, что строки пишутся и токен не раскрывается.
- [x] 5.3 В `DownloadFound` неотмеченные поисковые совпадения игнорировать с отпечатком длительности (как раньше `declineFound`, теперь `ignoreFound`); проверить тестом, что неотмеченный кандидат попадает в `QualityIgnored` с длительностью, а отмеченный — в очередь.

## 6. Фронтенд

- [x] 6.1 В `src/frontend/dist/index.html` переименовать секцию настроек в «Игнорируемые совпадения», пустое состояние — «Игнорируемых совпадений нет.», id `sRejectedList`/`sRejectedEmpty` → `sIgnoredList`/`sIgnoredEmpty`; в `app.js` заменить вызовы `RejectFound`/`UndoReject` на `IgnoreFound`/`UndoIgnore`, поле `QualityRejected` на `QualityIgnored`, переименовать `rejectQualityItem`/`undoRejected`/`renderRejectedList`; проверить `node --check` для извлечённого скрипта и `go build ./...`.
- [x] 6.2 В `qualityRow` поставить кнопку «Игнорировать» для поисковых совпадений, показывать длительности `Длина: 2:44 → 2:45` и `Длина не совпадает: 2:44 → 4:10` при расхождении больше 3 секунд (формат `м:сс` и `ч:мм:сс` для часа и больше); проверить визуально/стендом.
- [x] 6.3 Переименовать стенд `tests/quality_reject_check.js` в `tests/quality_ignore_check.js` и обновить её под кнопку «Игнорировать», строки длин, бейдж и возврат; обновить `tests/settings_check.js` под новые id и подписи; проверить `node tests/quality_ignore_check.js`, `node tests/settings_check.js`, `node tests/quality_check.js`.

## 7. Документация и интеграционная проверка

- [x] 7.1 Обновить `docs/15-flac-monitor.md`: раздел про игнорирование совпадения (кнопка «Игнорировать», отпечаток ID + длина, возврат в настройках) и абзац про сравнение длительности при поиске; добавить пользовательский блок в `CHANGELOG.md` в `## [Unreleased]` по правилам версионирования; проверить `python scripts/check-version.py`.
- [x] 7.2 Прогнать полный набор проверок: `go test ./...`, `go vet ./...`, `go build ./...`, стенды `node tests/quality_check.js`, `node tests/quality_ignore_check.js`, `node tests/settings_check.js`, `node tests/queue_check.js`, `node tests/splash_check.js`, `openspec validate --all`.

## Workflow follow-up

- Архивация change после ревью — по правилу проекта всегда с синхронизацией дельт в `openspec/specs/`.
- Версия проекта не поднимается до релиза; запись в `CHANGELOG.md` остаётся в `[Unreleased]`.
