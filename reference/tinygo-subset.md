# Поддерживаемое подмножество TinyGo (go-tinygo бандлы)

Источник: `services/mcphub/docs/tinygo-subset.md`

Производный документ (русский перевод с дополнениями для SDK). Не является
источником истины для parity-тестов — они сверяются с оригиналом.

---

## Тулчейн

**TinyGo 0.44.0** — серверный компилятор, используемый с Go 1.27.4.

Строка `tinygo-0.44.0` задаётся в поле `source.toolchain` манифеста и является
частью ключа кеша сборки: новая версия компилятора даёт отдельный ключ при
следующей сборке исходников. Уже опубликованный WASM продолжает исполняться.
При подаче исходников из чата SkillFactory выставляет текущий toolchain;
загрузку архива с другим `source.toolchain` платформа отклоняет до создания
заявки и называет нужную версию. При прямой подаче в MCPHub
задайте `source.toolchain: tinygo-0.44.0`: native-сборка проверяет точное
совпадение компилятора, для Docker оператор выбирает соответствующий образ.
Guest `go.mod` сохраняет `go 1.26`, это версия языка исходников.

---

## Флаги сборки (заморожены)

```
GOEXPERIMENT=nojsonv2 tinygo build -o out.wasm -target=wasm-unknown -buildmode=c-shared -scheduler=none .
```

| Флаг                       | Пояснение |
|----------------------------|-----------|
| `-target=wasm-unknown`     | Freestanding WebAssembly. **WASI выключен** — модуль не должен импортировать `wasi_snapshot_preview1`. Хаб не регистрирует WASI; любой WASI-импорт приводит к trap. Весь ввод-вывод, время и случайность проходят через `cap_call` (host capabilities), не syscall |
| `-buildmode=c-shared`      | *Reactor*-модуль: экспортирует `_initialize` вместо `_start`. Хаб вызывает `_initialize` однократно после инстанциирования, до первого вызова `handle` |
| `-scheduler=none`          | **Синхронный гость** — планировщик горутин отключён |

`testdata/build-fixtures.sh` дополнительно передаёт `-panic=trap` только при
перегенерации низкоуровневых runtime-фикстур. Этот fixture-only флаг не входит
в server publish/prepublish command.

Сервер задаёт `GOEXPERIMENT=nojsonv2` для native и Docker сборок. Go 1.27
по умолчанию включает jsonv2 даже для модулей `go 1.26`; это окружение сохраняет
совместимую с TinyGo реализацию `encoding/json`. Для операторского smoke
используйте TinyGo 0.44.0 с Go 1.27.4 в PATH; `embeddedpack/build.sh` и
`testdata/build-fixtures.sh` выставляют эту переменную сами.

---

## Инварианты гостя

- **Только синхронность.** Нет горутин, каналов, `time.Sleep`. Запуск горутины из
  экспортируемой функции паникует (tinygo#3095). `handle` — чистый «запрос → ответ».
- **Нет WASI / нет syscall.** Время, случайность, логирование, HTTP, KV, секреты —
  только через `cap_call`. Прямой доступ к ОС недоступен по конструкции.
- **Per-call инстанс.** Свежий экземпляр модуля создаётся на каждый вызов и
  уничтожается после возврата `handle`. Ручной `free` в Phase 1 не требуется.
- **Квоты.** `timeout_s` — принудительный execution budget, отсчёт начинается
  после подготовки вызова хабом (компиляции модуля); у интерактивного
  навыка он паузится на время `request_input`. `interaction_timeout_s` — общий
  бюджет ожидания форм. `memory_mb` должен быть ≤ 4096 (ограничение wazero).

---

## Поддерживаемое подмножество stdlib (наблюдаемое)

Список растёт по мере валидации бандлов; всё, не указанное ниже, считается
неподдерживаемым до доказательства обратного.

### `encoding/json`

Работает (используется в echo-fixture). Ограничения рефлексии TinyGo:

- **Только именованные структуры.** Используйте именованные типы для всех
  JSON-объектов; анонимные inline-структуры не проходят рефлексию TinyGo.
- **`json.RawMessage`** — сквозной pass-through без промежуточной декодировки;
  работает корректно.
- **`map[string]string`** round-trip подтверждён сгенерированной fixture
  `genroundtrip.wasm` (codegen roundtrip test).
- Предпочитайте простые плоские структуры; избегайте `interface{}`, встроенных
  типов (embedded types) и глубоко вложенных дженериков.

### `unsafe`

- `unsafe.Slice` — использовать для чтения/записи буферов, переданных через `alloc`.
- `unsafe.Pointer` — использовать для преобразований указателей при работе с ABI.

### Прочее

- Базовые типы, слайсы, `map[string]string`, `map[string]json.RawMessage` — работают.
- Форматирование (`fmt.Sprintf` и базовые операции) — работает.
- Стандартные алгоритмы и математика — как правило работают; проверяйте на конкретных случаях.
- `math`: с `-target=wasm-unknown` TinyGo 0.43 заменяет `math.Sin`, `math.Cos`,
  `math.Asin`, `math.Atan` и `math.Sinh` вызовами libm, а libm в этой цели нет:
  сборка падает при компоновке с `undefined symbol: sin` и подобными. Хостовый
  `go test` этого не видит. Используйте функции на чистом Go: `math.Sincos`,
  `math.Exp`, `math.Log`, `math.Sqrt`, `math.Pow`, `math.Hypot`, либо перенесите
  нужную функцию из `src/math` Go (лицензия BSD). Пример в репозитории платформы —
  `services/skillfactory/embeddedpack/testdata/2gis-shared/source/trig.go`.

---

## Генератор гостевого SDK

### `skillgen gen` (публичный SDK)

```bash
skillgen gen --manifest manifest.yaml --out source/
```

Генерирует `source/mcphub_gen.go`: frozen ABI boilerplate (`mcphub_abi_version`,
`alloc`, `cap_call` plumbing, `capInvoke`) плюс типизированные обёртки для объединения
`capabilities_required` по всем инструментам бандла.

Автор пишет только `func main() {}` (пустой) и `func handle(...)`.

Если `skillgen` не установлен:
```bash
go install github.com/iskradevs/skillsdk/cmd/skillgen@latest
```

### `mcphub gen` (платформенный инструмент, справочно)

```bash
mcphub gen --manifest manifest.yaml --out <dir>
```

Эквивалент для разработчиков платформы; генерирует тот же файл из того же набора
шаблонов (`sdk/codegen/templates/*.tmpl`). `skillgen` — публичный враппер над
той же логикой.

### Правила работы с `mcphub_gen.go`

- Файл помечен `// Code generated ... DO NOT EDIT`.
- Размещать рядом с `main.go` в одном `package main`.
- **Перегенерировать** после любого изменения `capabilities_required` в манифесте.
- Обёртка присутствует только для capabilities, объявленных хотя бы в одном
  `capabilities_required`; вызов необъявленной capability возвращает
  `capability_not_declared`.

---

## Дополнительные замечания

### Оператор: лимиты вызовов

Операторы могут ограничить число вызовов capability за один invoke через
`MCPHUB_CAPABILITY_CALL_LIMITS_JSON`. При превышении лимита — ошибка
`capability_call_limit_exceeded`; это бизнес-ошибка (завершите с тем, что есть),
не сбой инфраструктуры.

### Kill-gate (режим исполнения)

Хаб по умолчанию работает в режиме compiler (`wazero`). Если kill-gate
(бесконечный цикл при `timeout_s=1`) не срабатывает на целевой платформе,
установите `MCPHUB_WASM_MODE=interpreter` — в режиме интерпретатора
`WithCloseOnContextDone` форсирует проверку cancel.

### Производительность

Каждый вызов исполняется в **своём свежем `wazero` runtime** (полная изоляция): модуль
декодируется и проверяется заново. Машинный код недавно вызванных модулей хаб держит в
памяти процесса (до 64 МиБ wasm, вытесняется давно не использованный), поэтому
компилирует только первый вызов после старта хаба, новой версии или вытеснения.
`timeout_s` отсчитывается после подготовки вызова.
