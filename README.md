# Iskra Skill SDK

SDK для авторов программных навыков (скиллов) платформы **Искра**: инструмент генерации `skillgen`,
рабочие примеры и референс. Скилл собирается в WebAssembly и исполняется в песочнице
хаба per-call.

## Быстрый старт
1. Установи инструмент: `go install github.com/iskradevs/skillsdk/cmd/skillgen@latest`
2. Создай каркас: `skillgen init my-skill` (или возьми за основу `examples/` — `units` минимальный, `weather` — с HTTP).
3. Опиши скилл в `manifest.yaml` (см. `reference/manifest.md`) и обнови обёртки: `skillgen gen --manifest manifest.yaml --out source`.
4. Реализуй `source/main.go` (`handle()` + хелперы), покрой `*_test.go`.
5. Проверь и упакуй: `skillgen validate manifest.yaml`, `skillgen check .`, `skillgen pack .`.
6. Загрузи `manifest.yaml` + `source.zip` на платформе.

Пошагово для coding-агента — в `AGENTS.md` / `CLAUDE.md`.

## Проверка перед публикацией

- `skillgen validate` проверяет структуру `manifest.yaml`. Сырой `tool.id` должен
  занимать не более 64 байт UTF-8; слишком длинное имя отклоняется, а не
  обрезается молча.
- `skillgen check` быстро проверяет структуру манифеста и каталога `source/`,
  обязательные файлы и лимиты ресурсов. Локально SDK не ищет TinyGo, не
  опрашивает его версию и не запускает компиляцию.
- `skillgen pack` выполняет тот же structural preflight и создаёт
  детерминированный `source.zip`; отсутствие TinyGo не мешает упаковке. Перед
  проверкой повторный `pack` инвалидирует прежний сгенерированный архив, поэтому
  после ошибки рядом не остаётся устаревший `source.zip`.
- Каждый ресурс — любой файл, кроме `.go`, корневых `go.mod`/`go.sum` и файлов
  корневого `vendor/`, — должен занимать не более 65 536 байт. Ошибка называет
  точный `tool.id` или файл, а также фактическую длину/размер и лимит.
- Локальный `source/` плоский. На серверной archive boundary файлы `.go` и всё
  корневое дерево `vendor/` считаются compiler input, а не runtime resource;
  их содержимое и фактическое использование определяет TinyGo.
- Пути архива используют `/` и сохраняются без нормализации. NUL, обратная
  косая черта, абсолютный путь, `.`/`..`-элементы, `./` и повторный `/`
  отклоняются до распаковки. Стандартная ZIP-directory запись определяется по
  завершающему `/`; metadata-only directory без этого суффикса отклоняется.
- Успешные `check` и `pack` не доказывают компилируемость. Единственная
  compile/type-проверка выполняется серверным TinyGo во время
  publish/prepublish; local/server compiler parity не обещается. Ошибка типов
  может потребовать ещё один remote feedback cycle; это сознательная цена за
  один authoritative compiler.

## Container-скиллы (oci-image): cap-client

Скилл типа `oci-image` — MCP-сервер на stdio. Если хоть один его tool объявляет
`capabilities_required`, хаб мультиплексирует поверх stdio side-channel
возможностей (кадры с байтом `0x1e`). Такой скилл ОБЯЗАН оборачивать stdio в
`capstdio.Client` — иначе управляющие кадры хаба разорвут MCP-сессию:

```go
import (
    "github.com/iskradevs/skillsdk/capstdio"
    "github.com/modelcontextprotocol/go-sdk/mcp"
)

c := capstdio.NewStdioClient()
srv := mcp.NewServer(&mcp.Implementation{Name: "my-skill", Version: "1"}, nil)
// внутри tool-handler'а: вызов возможности (окно активно только во время tools/call)
res, err := c.Invoke(ctx, "kv", json.RawMessage(`{"op":"get","key":"state"}`))
_ = srv.Run(ctx, &mcp.IOTransport{Reader: c, Writer: c})
```

`Invoke` возвращает `*capstdio.EnvError` с теми же кодами, что WASM-обёртки
(`capability_not_declared`, `cap_no_invocation`, ...). Типизированные обёртки
для container-скиллов появятся вместе с write-возможностями (Фаза 1).

## Содержимое
- `cmd/skillgen` — генератор `mcphub_gen.go` из манифеста.
- `capstdio/` — guest cap-client для container-скиллов (oci-image).
- `examples/` — рабочие скиллы (manifest + TinyGo-исходник + тесты).
- `reference/` — спека манифеста v1, 12 capabilities, frozen ABI, подмножество TinyGo.

## Лицензия
Apache-2.0 (см. `LICENSE`).
