# Tasks

## 1. Подпись источника трека

- [x] 1.1 В `src/internal/ui/app.go` в `resolveLink` для одиночного трека формировать `Label` из `t.Label()` без префикса «Трек · », оставив префиксы «Плейлист · » и «Альбом · » без изменений; проверить `go build ./...` и `go test ./internal/ui ./internal/queue`.
- [x] 1.2 Проверить поиском, что «Трек · » больше нигде не формируется, и прогнать полный набор: `go test ./...`, `go vet ./...`, `go build ./...`, стенды `node tests/queue_check.js`, `node tests/settings_check.js`, `node tests/quality_check.js`, `node tests/quality_ignore_check.js`, `openspec validate --all`.

## Workflow follow-up

- Архивация change после ревью — по правилу проекта с синхронизацией дельт (дельт нет, `skip_specs: true`).
- Запись в `CHANGELOG.md` не требуется: правка подписи — косметика UI.
