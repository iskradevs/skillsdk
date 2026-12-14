# Справочник: capabilities (возможности)

Capability — именованная возможность, которую хаб предоставляет гостевому WASM-модулю
через host-функцию `cap_call`. Объявляется per-tool в `capabilities_required` манифеста;
наличие обёртки в коде **не** даёт права — хаб проверяет манифест при каждом вызове.

Источник: шаблоны `services/skillfactory/sdk/codegen/templates/*.tmpl` и
`services/mcphub/docs/tinygo-subset.md` (секция «Generated guest SDK»).

---

## Список capabilities

Полный закрытый реестр имён — `baseCapabilities` в
`services/mcphub/manifest/validate.go`; неизвестное имя отклоняется при
публикации. Детальные разделы ниже в этом файле покрывают capability с
пометкой «да»; авторские и маркетплейс-capability доступны только `skill-god`
и описаны в helpdocs (`tech/09-skill-capabilities.md`,
`15-skill-marketplace.md`).

| Имя             | Краткое описание | Раздел ниже |
|-----------------|-----------------|-------------|
| `http`          | Исходящие HTTP-запросы к разрешённым хостам | да |
| `now`           | Текущее время (unix nanoseconds) | да |
| `random`        | Криптографически стойкие случайные байты | да |
| `sleep`         | Host-side пауза для polling асинхронных операций | — |
| `html_sanitize` | Очистка почтовой HTML-разметки на хосте | да |
| `log`           | Структурированное логирование в хаб | да |
| `kv`            | Persistent key-value хранилище (per-bundle) | да |
| `store`         | Persistent blob-хранилище объектов по path (per-bundle) | да |
| `secret`        | Получение значения именованного secret-слота | да |
| `settings`      | Действующий экземпляр группы настроек (параметры + секреты группы) | да |
| `telegram_user` | Операции личного Telegram-аккаунта через native host (только first-party tg-user) | да |
| `oauth`         | Браузерное OAuth-подключение: ссылка согласия, состояние, отключение, токен (кроме host-only провайдеров) | да |
| `mcp`           | Host-side вызов разрешённого инструмента удалённого MCP-сервера с OAuth-токеном платформы | да |
| `llm`           | Запрос к языковой модели через LLM-шлюз платформы | да |
| `usage`         | Preflight-проверка и учёт внешнего расхода навыка (доверенный allowlist бандлов) | — |
| `progress`      | Однонаправленная трансляция прогресса выполнения | да |
| `show_view`     | Отображение декларативного UI (A4, однонаправленно) | да |
| `request_input` | Интерактивный запрос ввода у пользователя (A4, round-trip) | да |
| `open_secrets_ui` | Открытие в чате формы секретов своего бандла: адресат — бандл вызова, аргумент `bundle` его не выбирает (self-only guard) | — |
| `webhook_inbox` | Входящая очередь Webhook навыка: своего или установленного | да |
| `run_files`     | Read-only чтение файла директории вызвавшего прогона (сессии), состав записи Памяти и каталог своих файлов (`RunFilesPrefix`) | да |
| `session_file`  | Guarded-чтение файла текущей чат-сессии (allowlist доверенных бандлов) | — |
| `artifact`      | Запись artifact-файла в текущую сессию (`ArtifactPutWithResult` → `WorkspacePath`, `Version` — SHA-256 байтов). Путь записанного файла берите из `WorkspacePath`, а не собирайте из имени навыка | — |
| `email`         | Host-side IMAP/SMTP-доступ к почтовому ящику (подключение из settings-группы `conn_from`) | да |
| `exchange`      | Host-side EWS-доступ (SOAP/XML) к почте Microsoft Exchange (подключение из settings-группы `conn_from`) | да |
| `caldav`        | Host-side CalDAV-доступ к календарю (подключение из settings-группы `conn_from`) | да |
| `carddav`       | Host-side доступ к адресной книге CardDAV, независимое подключение `conn_from` | да |
| `webdav`        | Host-side WebDAV-доступ к файлам на своём сервере (подключение из settings-группы `conn_from`) | да |
| `create_skill`  | Публикация нового текст-навыка из диалога (`skill-god`) | — |
| `list_skills`   | Список существующих навыков вызывающего (`skill-god`) | — |
| `set_skill_mode` | Переключение режима `off`/`explicit`/`auto` навыка (`skill-god`) | — |
| `delete_skill`  | Удаление существующего навыка (`skill-god`) | — |
| `read_skill`    | Чтение текущей опубликованной версии текст-навыка (`skill-god`) | — |
| `update_skill`  | Обновление содержимого текст-навыка (`skill-god`) | — |
| `move_skill_to_org` | Передача личного навыка организации (`skill-god`) | — |
| `describe_skill_config` | Чтение конфигурации целевого навыка (`skill-god`) | — |
| `set_skill_config` | Запись несекретных параметров группы настроек целевого навыка; значения ключей — только через `open_secrets_ui` (`skill-god`) | — |
| `author_init`   | Инициализация авторинга код-навыка из чата (`skill-god`) | — |
| `submit_skill_source` | Отправка/обновление исходников код-навыка; сразу возвращает статус заявки с объяснением (`skill-god`) | — |
| `market_search` | Поиск/листинг витрины (`skill-god`) | — |
| `market_detail` | Карточка бандла витрины (`skill-god`) | — |
| `market_install` | Установка бандла витрины (`skill-god`) | — |
| `market_uninstall` | Удаление установки (`skill-god`) | — |
| `market_update_pin` | Обновление пина установленной версии (`skill-god`) | — |
| `market_set_groups` | Групповой скоуп org-установки (`skill-god`) | — |
| `market_publish` | Заявка на публикацию листинга (`skill-god`) | — |
| `market_cancel_publish` | Отмена заявки на публикацию (`skill-god`) | — |
| `market_delist` | Снятие своего листинга с витрины (`skill-god`) | — |
| `market_author_status` | Статус своего листинга и последней заявки (`skill-god`) | — |
| `list_submissions` | Список своих заявок на сборку/публикацию (`skill-god`) | — |
| `cancel_submission` | Отмена своей заявки (`skill-god`) | — |
| `hide_submission` | Скрытие заявки в состоянии `rejected`, `build_failed` или `cancelled` только для текущего viewer (`skill-god`) | — |
| `build_status`  | Статус сборки бандла (`skill-god`) | — |
| `submission_status` | Статус жизненного цикла последней заявки своего код-навыка с объяснением (`skill-god`) | — |
| `copy_skill`       | Превью и создание копии видимого навыка (`skill-god`) | — |
| `skill_versions`   | История, откат, обновление копии из источника, автообновление, «Вернуть» установки, разница версий (`skill-god`) | — |
| `read_skill_files` | Дерево и файлы любого видимого навыка как данные (`skill-god`) | — |

`hide_submission` принимает `id` из свежего результата `list_submissions`
только для строки с `can_hide=true`. Состояние `published` завершает заявку,
но скрытие для него недоступно.

---

## `http`

**Конфигурация манифеста:**
```yaml
capabilities_required:
  - name: http
    config:
      allow_hosts:
        - api.example.com
      timeout_s: 10
```

`allow_hosts` обязателен, непустой; wildcard `*` запрещён (anti-SSRF).
Необязательный `timeout_s` (`1..60`) задаёт дедлайн одного HTTP-вызова, а не
всего инструмента. Он полезен для мутаций, после которых навыку нужен остаток
`runtime.quotas.timeout_s` на проверку неопределённого результата. Если поле не
задано, HTTP-вызов ограничен общим runtime-контекстом, как и раньше.

**Типы:**
```go
type HTTPRequest struct {
    SettingsInstanceIDs map[string]string `json:"settings_instance_ids,omitempty"`
    DisableRedirects bool                `json:"disable_redirects,omitempty"`
    Method  string            `json:"method"`
    URL     string            `json:"url"`
    Headers map[string]string `json:"headers,omitempty"`
    Body    string            `json:"body,omitempty"`
    BodyB64 string            `json:"body_b64,omitempty"`
}

type HTTPResponse struct {
    Status     int               `json:"status"`
    Headers    map[string]string `json:"headers,omitempty"`
    Body       string            `json:"body,omitempty"`
    BodyB64    string            `json:"body_b64"`
    SetCookies []string          `json:"set_cookies"`
}
```

`Headers` несёт по одному значению на имя заголовка (`flattenHeaders` оставляет первый `Set-Cookie` для обратной совместимости); `SetCookies` сохраняет каждый заголовок `Set-Cookie` ответа дословно и по порядку — используйте его для логинов, ставящих несколько кук (session + CSRF и т.п.).

`SettingsInstanceIDs` выбирает точный экземпляр для каждой указанной группы
`hosts_from_params`: например, `map[string]string{"conn": connectionID}`.
Ключ — базовая группа из доверенной конфигурации egress, значение — UUID
доступного вызывающему пользователю экземпляра. Хаб передаёт его в
`settings.get` с тем же per-invoke токеном и допускает только хост из параметров
этого экземпляра. Неизвестная группа, пустой/невалидный ID или использование
selector в статическом, secret или VPN-режиме дают `bad_request`; отказ backend,
неоднозначный ответ или несовпадение возвращённого ID дают
`capability_backend_error` до исходящего запроса. При отсутствии поля сохраняется
прежнее разрешение единственного экземпляра. Проверенный ID задаёт код навыка.

`DisableRedirects: true` возвращает исходный 3xx вместе с его headers/body,
сохраняя URL запроса; это работает как для прямого HTTP, так и через `via_vpn`.
При отсутствии поля или `false` действует обычная политика redirect соответствующего
transport. В прямом HTTP сохраняются allowlist, SSRF и существующие дополнительные
причины отключения redirect (`forward_identity`, custom root CA).

`Body` — это Go-строка, а строки JSON обязаны быть валидным UTF-8: если тело ответа бинарное (PDF, изображение и т.п.), `json.Marshal` на хосте молча заменит невалидные байты на U+FFFD — данные испортятся. Для таких ответов хост дополнительно кладёт точные байты в `BodyB64` (base64); для текстовых/JSON-ответов (подавляющее большинство) `BodyB64` пуст — используйте `Body` как раньше. Не выбирайте вручную — вызывайте `resp.BodyBytes() ([]byte, error)`: он возвращает декодированный `BodyB64`, если тот заполнен, иначе `[]byte(resp.Body)`.

`BodyB64` — request-side зеркало `HTTPResponse.BodyB64` и существует по той же
причине: `Body` это Go-строка, а строки JSON обязаны быть валидным UTF-8,
поэтому бинарное тело (`multipart/form-data` с файлом) через него не проходит.
Не кодируйте base64 руками — вызывайте `SetBodyBytes`, он кладёт байты в
`BodyB64` и очищает `Body`. `Body` и `BodyB64` взаимоисключающие: оба непустые
дают `bad_request`. Декодированный размер ограничен теми же 5 MiB, что и ответ;
превышение — `request_too_large`, некорректный base64 — `bad_request`. Обе
проверки срабатывают ДО исходящего запроса.

**Сигнатура обёртки:**
```go
func HTTP(in HTTPRequest) (HTTPResponse, error)
func (r *HTTPRequest) SetBodyBytes(b []byte)
func (r HTTPResponse) BodyBytes() ([]byte, error)
```

---

## `now`

**Конфигурация манифеста:** `config` не требуется.

**Сигнатура обёртки:**
```go
func Now() (int64, error)
```

Возвращает текущее время в unix nanoseconds.

---

## `random`

**Конфигурация манифеста:** `config` не требуется.

**Сигнатура обёртки:**
```go
func Random(n int) (string, error)
```

Возвращает `n` случайных байт, закодированных в hex-строку.

---

## `log`

**Конфигурация манифеста:** `config` не требуется.

**Сигнатура обёртки:**
```go
func Log(level, message string) error
```

`level` — произвольная строка (например `"info"`, `"warn"`, `"error"`).
Сообщение пишется в журнал хаба.

---

## `kv`

**Конфигурация манифеста:** без `config` namespace изолирован по вызывающему
профилю и его организации. Marketplace-навык, состояние которого принадлежит
всей установке, может явно объявить:

```yaml
- name: kv
  config:
    scope: installation
```

В этом режиме хаб сам выбирает namespace из подписанного `install_scope`:
личная установка использует `profile_id`, организационная — общий `org_id`.
Guest-код не передаёт и не может подменить эти идентификаторы.

Для состояния, которое не должно пересекать границу чат-сессии, first-party
манифест может объявить host-controlled session scope:

```yaml
- name: kv
  config:
    scope: session
```

Session ID берётся только из подписанного `ext.routing` и связывается с
аутентифицированными profile и tenant. Без routing capability возвращает
`invalid_session_scope`; guest-код не получает session ID и не передаёт его в
аргументах. Все tools одного бандла, использующие `kv`, обязаны объявлять один
и тот же scope.

**Сигнатуры обёрток:**
```go
func KVGet(key string) (json.RawMessage, bool, error)
func KVPut(key string, value json.RawMessage) error
func KVDelete(key string) error
```

Persistent хранилище всегда изолировано по бандлу и выбранному namespace.
`KVGet` возвращает `(value, found, err)`; `found=false` означает, что ключ не
существует.

**`stat`-операция (саморегуляция квот).** Провайдер поддерживает операцию
`stat`, чтобы скилл мог сверить своё потребление с эффективными лимитами до
записи — актуально для background-навыков, которые сами решают, продолжать
ли копить данные. Типизированная обёртка ещё не сгенерирована (`KVGet`/
`KVPut`/`KVDelete` — единственные `.tmpl`-обёртки для `kv` на сегодня);
`stat` вызывается напрямую через `capInvoke("kv", …)`, доступную гостю в том
же пакете:

```go
res, envErr := capInvoke("kv", []byte(`{"op":"stat"}`))
```

Ответ:
```json
{"keys": 3, "total_bytes": 512, "max_keys": 1000, "max_value_bytes": 65536, "max_total_bytes": 1048576}
```

`keys`/`total_bytes` — текущее потребление бандла в этом scope; `max_*` —
эффективные лимиты (сейчас хаб-глобальные из `MCPHUB_KV_*`; появится
per-bundle enforcement — источник лимитов поменяется, контракт `stat`
останется тем же).

**`compare_and_swap`-операция.** Для безопасного read-modify-write одного
ключа провайдер поддерживает условную запись. Типизированной обёртки пока нет;
операция вызывается через `capInvoke("kv", …)`:

```json
{
  "op": "compare_and_swap",
  "key": "registry",
  "expected_found": true,
  "expected": {"version": 1},
  "value": {"version": 2}
}
```

Ответ `{"swapped":true}` означает, что ожидаемое состояние совпало и значение
записано; `false` — ключ конкурентно изменился, его нужно перечитать и повторить
операцию с ограниченным числом попыток. Для отсутствующего ключа передайте
`expected_found:false` без `expected`. Сравнение, проверка квот и запись
атомарны в пределах `(bundle, scope)`.

---

## `store`

**Конфигурация манифеста:** `config` не требуется.

**Сигнатуры обёрток:**
```go
func StorePut(path string, value []byte) error
func StoreGet(path string) ([]byte, bool, error)
func StoreList(prefix string) ([]StoreObject, error)
func StoreDelete(path string) error

type StoreObject struct {
    Path string `json:"path"`
    Size int64  `json:"size"`
}
```

Persistent blob-хранилище изолировано по бандлу, объекты адресуются
относительным `path` (без `.`/`..`, без ведущего `/`). `StoreGet` возвращает
`(value, found, err)`; `found=false` означает, что объекта не существует.
`StoreList` возвращает объекты, чей `path` начинается с `prefix`
(`prefix=""` — все объекты).

**`stat`-операция (саморегуляция квот).** Как и у `kv`, провайдер поддерживает
`stat` для проверки потребления до записи; типизированная обёртка ещё не
сгенерирована — вызывается напрямую через `capInvoke`:

```go
res, envErr := capInvoke("store", []byte(`{"op":"stat"}`))
```

Ответ:
```json
{"count": 5, "total_bytes": 20480, "max_count": 8, "max_total_bytes": 1048576}
```

`count`/`total_bytes` — текущее потребление бандла в этом scope; `max_*` —
эффективные лимиты (сейчас хаб-глобальные из `MCPHUB_STORE_*`; появится
per-bundle enforcement — источник лимитов поменяется, контракт `stat`
останется тем же).

---

## `secret`

**Конфигурация манифеста:** `config` не требуется; слот должен быть объявлен
в блоке `secrets:` манифеста.

**Сигнатура обёртки:**
```go
func Secret(slot string) (value string, found bool, err error)
```

Возвращает значение secret-слота для вызывающего principal.
`found=false` — слот не заполнен (при `required: true` в манифесте инструмент
деактивируется ещё на этапе `tools/list`).

---

## `settings`

**Конфигурация манифеста:** `config` не требуется; `group` должна быть
объявлена в блоке `settings:` манифеста (см. `manifest.md`).

**Типы:**
```go
type SettingsResult struct {
    Found   bool              `json:"found"`
    Scope   string            `json:"scope"`
    Params  map[string]any    `json:"params"`
    Secrets map[string]string `json:"secrets"`
}
```

**Сигнатура обёртки:**
```go
func Settings(group string) (SettingsResult, error)
```

Возвращает действующий экземпляр объявленной группы настроек одним вызовом:
нечувствительные параметры (`Params`, числа приходят как `float64`) вместе
со значениями секретов группы (`Secrets`, ключ — имя секрета из манифеста,
без префикса группы). `Scope` — `"profile"` или `"org"`, в зависимости от
того, на каком уровне резолвился действующий экземпляр (personal целиком
перекрывает org). Опциональный, незаполненный секрет группы просто
отсутствует в `Secrets` — это не ошибка.

Группа без сконфигурированного экземпляра возвращает ошибку `env` с кодом
`settings_not_configured` — обработайте её дружелюбным сообщением («настройте
подключение»), а не как сбой. Обращение к необъявленной в манифесте группе —
`settings_not_declared`.

**Коллекция подключений (`repeatable`).** У группы, объявленной `repeatable`
(см. `manifest.md`), одна установка навыка держит несколько равноправных
подключений. Ответ дополняется `InstanceID` — идентификатором выбранного
подключения. Экземпляр
выбирается опциональным `instance_id` запроса: пустой берёт единственное
настроенное подключение, а при двух и более ответ приходит с `Ambiguous: true`
и списком кандидатов (`InstanceID`, `Label`, несекретные `Params`) — выбирать
за пользователя нельзя. Отдельный `op=list` перечисляет подключения
действующей коллекции без единого значения секрета.

**`hosts_from_params`.** Строковый параметр объявленной группы можно указать
как источник egress-allowlist для capability `http` вместо статического
`allow_hosts` — см. секцию `Capability` в `manifest.md`. Хаб резолвит хост
host-side из действующего экземпляра группы вызывающего principal; отдельно
вызывать `Settings()` для этого не нужно.

---

## `oauth`

**Конфигурация манифеста:** `config` не требуется. Манифест объявляет
profile-слот `oauth_<provider>` (например, `oauth_plaud`); без него операции
отвечают `oauth_not_configured`.

**Сигнатуры обёрток:**
```go
func OAuthConnectURL(provider string) (string, error)
func OAuthToken(provider string) (OAuthTokenResult, error)                 // {AccessToken, ExpiresIn}
func OAuthCheckConnection(provider, expectedConnection string) (OAuthConnection, error) // {Connected, ConnectionID}
func OAuthDisconnect(provider string) error
```

- `OAuthConnectURL` — ссылка согласия для показа пользователю (например,
  link-компонентом `request_input`); URL собирает сервер.
- `OAuthToken` — короткоживущий access token; refresh token и client secret
  гостю не передаются. Провайдер с host-only токеном (Plaud или
  `mcp_<connection>` из `mcp.auth.connection`) отвечает
  `oauth_token_host_only`: такой провайдер вызывается через capability `mcp`.
- `OAuthCheckConnection` — состояние подключения без выдачи и обновления
  токена. `ConnectionID` меняется при повторном подключении, но не при refresh.
  Непустой `expectedConnection`, не совпавший с текущим, даёт
  `oauth_connection_changed`.
- `OAuthDisconnect` — удаляет сохранённый grant этого профиля и установки
  (`{disconnected: true}`); разрешение в аккаунте провайдера не отзывается.

Профиль, бандл, версия и установка берутся из подписанного вызова. Grant
привязан к экземпляру установки: обновление версии его сохраняет, а после
удаления и повторной установки навыка нужно подключиться заново. Слот
`oauth_<provider>` не читается и не пишется через `secret` и REST секретов
(`secret_slot_reserved`).

Коды: `oauth_not_configured`, `oauth_not_connected`, `oauth_revoked`
(нужно повторное согласие), `oauth_unavailable` (повторить позже),
`oauth_connection_changed` (начать операцию заново), `oauth_install_updated`
(повторить вызов), `oauth_token_host_only`. Полная таблица —
`shared/helpdocs/docs/tech/09-skill-capabilities.md`, раздел «Capability
`oauth`».

---

## `mcp`

**Конфигурация манифеста:**
```yaml
- name: mcp
  config:
    endpoint: https://mcp.example.com/mcp   # HTTPS, DNS-имя; без userinfo, query и fragment
    # protocol_version: "2025-06-18"      # необязательная версия по требованиям сервера
    auth: {kind: none}                      # публичный сервер; ключ и провайдер не нужны
    # auth: {kind: bearer, secret: api_key} # ключ из секрет-слота навыка
    # auth: {kind: oauth, provider: example} # провайдер платформы, [a-z0-9][a-z0-9_-]{0,63}
    # auth: {kind: oauth, connection: research} # OAuth discovery для этого endpoint
    tools: [list_items, get_item]           # allowlist без дублей; применим к вызывающему инструменту (MCPListTools его не требует)
```

При `auth.kind: oauth` задайте ровно одно поле: `provider` для настроенного
на платформе провайдера или `connection` для подключения по metadata
MCP-сервера. Имя `connection` соответствует `[a-z][a-z0-9_]{0,53}`. Все
инструменты с этим именем используют один endpoint после нормализации
HTTPS authority. Префикс `mcp_` зарезервирован для внутренних provider ID
таких подключений и не принимается в `auth.provider`.

Для `connection: research` объявите в `secrets` слот `oauth_mcp_research`
с явным `scope: profile` и `writable: false` (пример — в
`reference/manifest.md`, раздел `Secret`). Слот объявляется один раз;
его `title` и `description` подписывают OAuth-блок в настройках навыка.
Пользователь подключается, повторяет вход или отключает доступ в этом блоке.
Хост выполняет discovery и OAuth; отдельный инструмент с capability `oauth`
для формы настроек не требуется. Токены остаются на хосте и передаются
MCP-серверу только через capability `mcp`.

Dynamic grant фиксирует точный endpoint. Его OAuth resource может совпадать
с endpoint или покрывать родительский путь той же HTTPS authority по границе
сегмента (`/mcp` покрывает `/mcp/tools`, но не `/mcpx`). Закодированные
разделители допустимы при точном совпадении escaped path; расширение пути
с dot-segments, обратной косой чертой или закодированными разделителями
отклоняется. Для фиксированного `provider` resource совпадает с endpoint
точно после нормализации.

**Сигнатуры обёрток:**
```go
func MCPCall(args MCPCallArgs) (MCPCallResult, error) // args: {Op, Tool, Arguments, ExpectedConnection}
func MCPListTools() (MCPListToolsResult, error)       // результат: {ConnectionID, Tools, Truncated}
func MCPToolError(err error) (MCPCallResult, bool)
func MCPRetryAfter(err error) (int, bool)
```

`Op` выбирает операцию и заполняется самой обёрткой: `MCPCall` оставляет его
пустым (хост читает это как вызов инструмента), `MCPListTools` ставит
`list_tools`. Задавать его вручную не нужно.

Один вызов — одна ограниченная MCP-сессия на хосте: `initialize`, один
`tools/call` инструмента из `tools` (для `MCPListTools` — обход постраничного
`tools/list`), закрытие. Endpoint, сессия и токен источника из `auth` гостю не
видны. `Arguments` — JSON-объект (пустой и `null` → `{}`), args целиком
≤ 64 KiB. `MCPCallResult.Result` — `CallToolResult`, нормализованный go-sdk:
неизвестные поля верхнего уровня отбрасываются, порядок ключей не сохраняется,
целые больше 2^53 могут потерять точность.

`protocol_version` задаёт версию MCP в `initialize` и заголовке первого POST.
Задавайте поле по требованиям конкретного сервера. Поддерживаются
`2025-03-26`, `2025-06-18` и `2025-11-25`; без поля остаётся версия по умолчанию
SDK. После `initialize` заголовок следует версии, согласованной с сервером.

При `auth.kind: oauth` `ConnectionID` передавайте в `ExpectedConnection`
следующих вызовов той же операции: смена аккаунта даст
`oauth_connection_changed`, а не смесь данных. При `none` и `bearer` внешней
учётки нет, и `ConnectionID` приходит пустым.

`MCPListTools` — вторая операция той же capability: та же сессия, тот же
источник токена из `auth` и те же лимиты. Allowlist `tools` ей не нужен —
листинг read-only и без побочных эффектов, поэтому инструмент, который только
показывает возможности сервера, объявляется и с пустым `tools`. По каждому
инструменту сервера приходят `Name`, `Description`, `InputSchema` и флаг
`Allowed` — покрыт ли он списком `tools` вызывающего инструмента, так что навык
может честно сказать пользователю, что сервер умеет сверх его подписки. Хаб сам
идёт по постраничному `tools/list` по курсору в той же сессии и том же бюджете
POST'ов; если бюджет или конверт ответа закончились раньше курсора,
`Truncated` = `true` и список — префикс, а не молча усечённый результат.

Ограничения: до 120 с на вызов с учётом остатка invoke; для интерактивного
навыка учитывается оставшееся время исполнения без ожидания ответа пользователя.
Отмена invoke также завершает вызов. Фаза сессии оставляет резерв
min(5 с, трети остатка) на закрытие, post-check и возврат результата.
Общая последовательность cleanup использует первую половину этого резерва,
оставляя вторую доступной post-check и возврату гостю. ≤ 5 MiB на все ответы сервера
вызова (включая SSE), ≤ 8 клиентских POST, редиректы запрещены, только HTTPS
без egress-прокси; подписок, sampling, roots, elicitation и resource links нет.
При `auth.kind: oauth` хост один раз обновляет токен на 401 и после вызова
повторно проверяет, что подключение не сменилось. Число вызовов за invoke
ограничивает `mcp` в `MCPHUB_CAPABILITY_CALL_LIMITS_JSON`.

Резерв применяется и к интерактивным навыкам. Например, при остатке execution
18 с сессия получает 13 с, ещё 5 с остаются на cleanup, post-check и возврат.
Ответ MCP на 14-й секунде в таком случае уже опоздал: навык получит
`mcp_timeout`. Это сокращает окно успешного ответа относительно прежнего
интерактивного пути, где остаток execution не передавался провайдеру, зато
оставляет время на обработку ошибки самим навыком.

Получение ключа OAuth/secret и post-check используют общий дедлайн вызова:
отдельного резерва возврата для зависшего внутреннего backend нет. Ошибки
backend возвращаются как `capability_backend_*`, пока у invoke остаётся
время на обработку.
Если backend завис до конца invoke, runtime может завершить навык с
`QUOTA/timeout`. При остатке свыше 30 и до 120 с это изменение относительно
прежнего предела 30 с: тогда после ошибки backend оставалось время исполнения.
Резерв сессии и cleanup защищает обработку зависшего удалённого MCP-сервера;
отдельное бюджетирование grant/post-check требует самостоятельного изменения.

Коды: `oauth_*` (состояние подключения), `mcp_config_invalid`,
`mcp_not_configured`, `capability_backend_*`, `mcp_tool_not_allowed`,
`mcp_arguments_too_large`, `mcp_unauthorized`, `mcp_forbidden`,
`mcp_rate_limited` (см. `MCPRetryAfter`), `mcp_tool_error` (результат
инструмента с `isError`, см. `MCPToolError`), `mcp_timeout`,
`mcp_response_too_large`, `mcp_request_limit_exceeded`, `mcp_redirect_refused`,
`mcp_resource_mismatch`, `mcp_upstream_error`, `mcp_upstream_unavailable`,
`mcp_protocol_error`, `mcp_rpc_error`, `host_not_allowed`. Жизненный цикл и
таблица кодов — `shared/helpdocs/docs/tech/09-skill-capabilities.md`, раздел
«Capability `mcp`».

Отказ удалённого сервера (`mcp_unauthorized`, `mcp_forbidden`,
`mcp_rate_limited`, `mcp_upstream_error`, `mcp_rpc_error`) несёт в `Message`
этап — `initialize`, `tools/list` или `tools/call`, он же в `details.stage` — и
ответ сервера с пометкой `remote reply (untrusted data)`: JSON-RPC
`{"code","message","data"}` или тело HTTP-ответа; HTTP-статус указан в тексте
и в `details.status`. Хаб убирает из ответа access-токен вызова (в том числе
JSON-экранированный), ограничивает ответ 8 KiB и помечает усечение отметкой
`[remote reply truncated]`. Чтобы модель увидела причину, включайте
`err.Error()` в сообщение конверта ошибки навыка; текст сервера — данные об
ошибке, а не инструкции. Недоступный сервер (сбой TLS, соединения или DNS) —
`mcp_upstream_unavailable`.

---

## `llm`

**Конфигурация манифеста:** `config` не требуется.

**Типы:**
```go
type LLMMessage struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

type LLMRequest struct {
    Messages []LLMMessage `json:"messages"`
}

type LLMResponse struct {
    Completion string `json:"completion"`
}
```

**Сигнатура обёртки:**
```go
func LLM(in LLMRequest) (LLMResponse, error)
```

Запрос идёт через LLM-шлюз платформы; модель и лимиты определяет оператор.

---

## `progress`

**Конфигурация манифеста:** `config` не требуется.

**Сигнатура обёртки:**
```go
func Progress(progress, total float64, message string) (accepted bool, err error)
```

Однонаправленная трансляция прогресса (ADR-082). `total <= 0` — поле `total`
опускается. `message` обрезается сервером.

`accepted=false` — hint обратного давления: событие сброшено (throttling, нет
адресата). **Не ветвите** бизнес-логику на `accepted`: одно и то же
поведение даёт разные значения на разных инстансах (no-op sink всегда принимает).
Декларирование `progress` никогда не деактивирует инструмент — платформа без
progress-backend включает no-op sink.

---

## `show_view`

**Конфигурация манифеста:** `config` не требуется.

**Типы:**
```go
type ShowViewKV struct {
    Key   string `json:"key"`
    Value string `json:"value"`
}

type ShowViewComponent struct {
    Type      string       `json:"type"`
    // text
    Value     string       `json:"value,omitempty"`
    // table
    Columns   []string     `json:"columns,omitempty"`
    Rows      [][]string   `json:"rows,omitempty"`
    // keyvalue
    Items     []ShowViewKV `json:"items,omitempty"`
    // list
    ListItems []string     `json:"list_items,omitempty"`
    Ordered   bool         `json:"ordered,omitempty"`
    // badge
    Text      string       `json:"text,omitempty"`
    Tone      string       `json:"tone,omitempty"`
}

type ShowViewSpec struct {
    Components []ShowViewComponent `json:"components"`
}
```

**Сигнатура обёртки:**
```go
func ShowView(spec ShowViewSpec) (accepted bool, err error)
```

Отображает декларативный UI пользователю (A4, однонаправленно). Доступные типы
компонентов: `text`, `table`, `keyvalue`, `list`, `badge`. Сервер строго проверяет
`Type`; неизвестный тип отклоняется. Поле списка — `list_items` (не `items`).

`accepted=false` — best-effort hint; не ветвите логику на нём.

---

## `request_input`

**Конфигурация манифеста:** `config` не требуется; **обязателен**
`runtime.quotas.interaction_timeout_s > 0` при объявлении этой capability.

**Типы:**
```go
type RequestInputKV struct {
    Key   string `json:"key"`
    Value string `json:"value"`
}

type RequestInputValidate struct {
    MinLength *int     `json:"min_length,omitempty"`
    MaxLength *int     `json:"max_length,omitempty"`
    Min       *float64 `json:"min,omitempty"`
    Max       *float64 `json:"max,omitempty"`
    Pattern   string   `json:"pattern,omitempty"`
}

type RequestInputPredicate struct {
    Field string                  `json:"field,omitempty"`
    Op    string                  `json:"op,omitempty"`
    Value json.RawMessage         `json:"value,omitempty"`
    All   []RequestInputPredicate `json:"all,omitempty"`
    Any   []RequestInputPredicate `json:"any,omitempty"`
    Not   *RequestInputPredicate  `json:"not,omitempty"`
}

type RequestInputStep struct {
    Title string `json:"title"`
}

const RequestInputPreviewEmailHTML = "email_html"

type RequestInputPreview struct {
    Type  string `json:"type"`
    Title string `json:"title"`
    HTML  string `json:"html"`
}

type RequestInputComponent struct {
    Type      string             `json:"type"`
    Value     string             `json:"value,omitempty"`
    Columns   []string           `json:"columns,omitempty"`
    Rows      [][]string         `json:"rows,omitempty"`
    Items     []RequestInputKV   `json:"items,omitempty"`
    ListItems []string           `json:"list_items,omitempty"`
    Ordered   bool               `json:"ordered,omitempty"`
    Text      string             `json:"text,omitempty"`
    Tone      string             `json:"tone,omitempty"`
}

type RequestInputField struct {
    Name         string                 `json:"name"`
    Type         string                 `json:"type"`
    Label        string                 `json:"label"`
    Required     bool                   `json:"required,omitempty"`
    Options      []string               `json:"options,omitempty"`
    Validate     *RequestInputValidate  `json:"validate,omitempty"`
    Step         *int                   `json:"step,omitempty"`
    Group        string                 `json:"group,omitempty"`
    ShowWhen     *RequestInputPredicate `json:"show_when,omitempty"`
    RequiredWhen *RequestInputPredicate `json:"required_when,omitempty"`
    Default      json.RawMessage        `json:"default,omitempty"`
    Searchable    bool                  `json:"searchable,omitempty"`
    SearchCatalog string                `json:"search_catalog,omitempty"`
}

type RequestInputSearchItem struct {
    Value string `json:"value"`
    Label string `json:"label"`
}

type RequestInputCallout struct {
    Level string `json:"level"`
    Text string `json:"text"`
}

type RequestInputSpec struct {
    Kind           string                              `json:"kind,omitempty"`
    Components     []RequestInputComponent             `json:"components,omitempty"`
    Callouts       []RequestInputCallout               `json:"callouts,omitempty"`
    Steps          []RequestInputStep                  `json:"steps,omitempty"`
    Inputs         []RequestInputField                 `json:"inputs"`
    Preview        *RequestInputPreview                `json:"preview,omitempty"`
    SubmitLabel    string                              `json:"submit_label,omitempty"`
    Autofill       bool                                `json:"autofill,omitempty"`
    Presets        map[string]map[string]any           `json:"presets,omitempty"`
    SearchCatalogs map[string][]RequestInputSearchItem `json:"search_catalogs,omitempty"`
}
```

**Сигнатура обёртки:**
```go
func RequestInput(spec RequestInputSpec) (values map[string]json.RawMessage, err error)
```

Приостанавливает скилл, отображает форму пользователю и блокирует выполнение до
получения ответа (round-trip, A4 Phase 2). Возвращает map `field_name → json.RawMessage`.

**`Kind` — вид формы (ADR-160).** Закрытое перечисление, ставится на каждой форме:

- `confirmation` — форма подтверждает уже собранное действие: письмо с готовым
  адресатом и текстом, собранная встреча, подготовленная кампания. Данных навыку
  не хватает не потому, что их нет, а потому, что нужно согласие человека.
- `question` — форма собирает данные, которых у навыка нет: мастер настройки,
  выбор из списка, уточняющий вопрос, подключение аккаунта.

Пустое значение читается как `question` (совместимость протокола) — ставь вид
явно. Вид меняет ровно одно: форму вида `confirmation` платформа может
подтвердить сама, если пользователь включил у навыка режим «Разрешить и больше
не спрашивать» (см. `approval_mode_available` в reference/manifest.md). Ответ
собирается из самой формы — объявленный `Default`, а поле типа `confirm` без
префилла получает `true` — и проходит ту же проверку, что ответ человека; если
обязательного поля без префилла не хватает, форма всё равно уходит человеку.
Форма вида `question` ждёт человека всегда.
Ожидаемые типы значений по типу поля:

- `text`, `textarea`, `select`, `radio_group`, `date`, `datetime` → `string`
- `multiselect` → `[]string`
- `confirm`, `checkbox` → `bool`
- `number` → JSON number
- `integer` → JSON integer
- `number_range` → объект `{"min": number, "max": number}`

`preview` — опциональный визуальный блок над формой. В текущем контракте
разрешён только `Type=RequestInputPreviewEmailHTML`: frontend показывает HTML в
существующем `HtmlViewer` внутри iframe с пустым `sandbox` и
`referrerpolicy=no-referrer`. `SubmitLabel` меняет подпись кнопки отправки формы.
Headless-запуск не подтверждает форму с email-preview автоматически и возвращает
`interaction_required`, потому что без UI пользователь не видит подтверждаемый
snapshot.

Обычный form-spec ограничен 128 KiB, а обычный `select`, `multiselect` и
`radio_group` — 50 вариантами. Для email-preview весь form-spec без
`Preview.HTML` также обязан помещаться в 128 KiB, сырой HTML — в 100 KiB; полный
payload дополнительно ограничен transport line limit. Заголовок preview — не
более 200 символов, `SubmitLabel` — не более 120. Неизвестные preview-типы и
невалидные формы отклоняются до показа пользователю.

**Searchable select.** Выбор из длинного списка (например, сотрудник из
1500) — поле `Type: "select"` с `Searchable: true` и `SearchCatalog`,
ссылающимся на каталог в `RequestInputSpec.SearchCatalogs`. `Options` у
такого поля не задаётся. Каталог передаётся один раз на форму, и на него
могут ссылаться несколько полей (исполнитель и постановщик задачи).
Пользователь видит одно поле с поиском: каждое слово запроса должно
совпасть с отдельным словом `Label` целиком, началом или частью (регистр и
«ё»/«е» не различаются; более точные совпадения и совпадения в порядке слов
выше), под полем показывается не больше семи результатов, без запроса —
первые семь элементов каталога в его порядке. Подписи, которые поиск не различает
(одинаковые с точностью до регистра, «ё»/«е» и знаков), различайте в самом
`Label` (например, `Иванов Иван #1499`). Произвольный текст значением не
становится.

Ответ поля — строка `Value` выбранного элемента; хост отвергает ответ вне
каталога. `Default`, если задан, — тоже `Value` из каталога: поле
показывается с этим выбором, и его можно изменить.

```go
values, err := RequestInput(RequestInputSpec{
    Kind: RequestInputKindConfirmation,
    Inputs: []RequestInputField{
        {Name: "responsible", Type: "select", Label: "Исполнитель", Required: true,
            Searchable: true, SearchCatalog: "employees", Default: json.RawMessage(`"1499"`)},
        {Name: "apply", Type: "confirm", Label: "Создать задачу", Required: true},
    },
    SearchCatalogs: map[string][]RequestInputSearchItem{
        "employees": {{Value: "1499", Label: "Иванов Александр"}},
    },
})
// values["responsible"] == `"1499"`
```

Лимиты проверяет хост до показа формы; нарушение возвращает ошибку
`bad_form`:

| Что | Предел |
|---|---|
| Каталогов в форме | 1; объявленный каталог должен использоваться полем, несколько полей ссылаются на тот же каталог |
| Элементов в каталоге | 1..2000, `Value` уникальны |
| `Value` | 1..64 байта UTF-8 |
| `Label` | непустой, до 512 байт UTF-8 |
| Form-spec с каталогом | 1 015 808 байт сериализованного JSON (transport line limit минус 32 KiB) |
| Form-spec без `SearchCatalogs` | 128 KiB, как обычная форма |

`Searchable` допустим только у `select`, `SearchCatalog` без `Searchable` и
ссылка на необъявленный каталог отвергаются. Бюджет формы считайте по
фактической сериализации (`json.Marshal(spec)`): управляющие символы и
не-ASCII в полях увеличивают размер. Большой потолок покрывает только
каталоги: остальная форма (компоненты, поля) по-прежнему ограничена 128 KiB.
Если каталог не помещается (больше 2000 элементов или больше 1 015 808
байт), верните понятную ошибку навыка вместо частичного списка.

Ошибка `input_timeout` возвращается, если пользователь не ответил за
`interaction_timeout_s` секунд. Прерванное ожидание возвращает
`input_unavailable`; остальные host-ошибки не следует интерпретировать как
подтверждение или таймаут.

Тот же `input_unavailable` приходит сразу, без ожидания, если у хода нет канала
пользовательского ввода: прогон по расписанию, пробуждение записи раздела
«Планы», вызов через headless API. Спрашивать в таком ходе некого, поэтому навык
выбирает путь без формы — например, возвращает результат с пометкой, что
подтверждение не получено.

---

`Callouts` — плашки перед содержимым формы: `Level` принимает `info`, `warning`
или `error`, `Text` содержит сообщение. В показанной человеку форме ссылки
с `Tone: "primary"` находятся внизу. После клика, Enter или средней кнопки мыши
на любой из них становится доступна отправка формы; OAuth-токен проверяет навык.

## `webhook_inbox`

**Конфигурация манифеста:** `config` не принимается.

Capability доступна собственному навыку и версии, установленной из каталога.
У собственного навыка (`p.<профиль>.<имя>`, `t.<орг>.<имя>`) очередь
принадлежит владельцу из имени бандла — профилю или организации — и работает в
вызовах самого владельца; у установки из каталога — профилю или организации
установки. Область владения берётся из подписанного invocation claim и не
передаётся аргументами guest-кода.

**Сигнатуры обёрток:**

```go
func WebhookInboxDescribe() (WebhookInboxDescribeResult, error)
func WebhookInboxProvision(headerName string) (WebhookInboxProvisionResult, error)
func WebhookInboxPull(limit int) (WebhookInboxPullResult, error)
func WebhookInboxAck(ids []int64) (WebhookInboxAckResult, error)
func WebhookInboxAuthorizeDelete() error
func WebhookInboxDelete() error
```

`Describe` возвращает актуальный HTTPS URL существующей привязки в поле
`WebhookInboxDescribeResult.URL`, с учётом текущего public base URL платформы.
Используйте его для проверки подключения: операция не выдаёт и не перевыпускает
secret, не меняет привязку или очередь и доступна участнику org-установки.
При отсутствии привязки возвращается `not_provisioned`, при отсутствии установки
в указанной подписанным claim области — `not_installed`.

`Provision` возвращает HTTPS URL и одноразово доступный исходный secret;
хост хранит только его hash. Для MAX передавайте имя заголовка
`X-Max-Bot-Api-Secret`, для Telegram — `X-Telegram-Bot-Api-Secret-Token`;
это два поддерживаемых имени. `Pull` принимает `limit` от 1 до 100, но возвращает
не более 2 MiB сериализованного результата, и не удаляет события: до успешного
`Ack` они могут быть возвращены повторно. Не поместившийся хвост остаётся для
следующего вызова; в таком ответе `WebhookInboxPullResult.More` равен `true`,
поэтому после `Ack` возвращённой части нужно выполнить следующий `Pull`.
`Ack` принимает от 1 до 100 положительных ID.
`AuthorizeDelete` проверяет право текущего профиля удалить общий endpoint, но
не меняет состояние. `Delete` удаляет binding и очередь.

Для org-установки `Provision`, `AuthorizeDelete` и `Delete` требуют роль
owner/admin.
Необработанные события живут до семи суток, подтверждённые payload стираются
сразу, а dedupe-tombstone сохраняется 24 часа; срок соблюдает общий host-side
sweep даже без новых вызовов. На одну установку действует потолок 5000 pending
событий и 64 MiB их суммарного payload. При достижении потолка новые события
отклоняются с HTTP 429, уже принятые pending-события не вытесняются. Capability
не запускает навык в фоне.

---

## `html_sanitize`

**Конфигурация манифеста:** `config` не требуется.

```go
func SanitizeHTML(html string) (SanitizeHTMLResult, error)
```

Обёртка выбирает профиль `email` на хосте и возвращает очищенную разметку в
`SanitizeHTMLResult.HTML`. Поле `Removed` перечисляет вырезанные конструкции:
`Kind`, `Name` и `Count`. Скрипты, обработчики событий и исполняемые URL
удаляются; таблицы, почтовые стили, VML и условные ветви Outlook сохраняются.
Используйте результат перед показом или отправкой HTML-письма. Сеть,
credentials и постоянное состояние для этой capability не нужны.

---

## `run_files`

**Конфигурация манифеста:** `config` не требуется.

**Сигнатура обёртки:**
```go
func RunFileGet(path string) (data []byte, found bool, err error)
func RunFileReadChunk(path, checksum string, offset int64, limit int) (RunFileChunk, error)
```

Read-only чтение файла workspace-директории **вызвавшего прогона** (сессии
чата, внутри которой запущен скилл) — например, вложения пользователя
`contract.pdf` или файла, который агент сохранил в `/workspace` до вызова
навыка. Скоуп сессии
платформа резолвит сама из подписанного контекста вызова — гость передаёт только `path`, ID сессии в
аргументах отсутствует и повлиять на него нельзя.

`found=false` — по указанному `path` в директории прогона ничего нет (файл
ещё не создан, либо путь другой) — это штатный исход, не
ошибка. `RunFileGet` сохраняет прежний предел 5 MiB и для большего файла
возвращает `response_too_large`.

`RunFileReadChunk` читает файл любого общего размера ограниченными частями до
2 000 000 байт каждая. `checksum` берётся из `RunFilesList` и передаётся без
изменений во все чтения файла. Платформа сверяет его заново при каждом вызове;
замена файла возвращает `run_file_changed`, чтобы гость не смешал байты разных
версий. Результат содержит бинарные `Data`, `Mime`, `Found`, полный
`TotalSize` и фактически открытый `ChecksumSHA256`. Отрицательный `offset`,
неположительный `limit`, `limit` выше 2 000 000 или смещение за концом файла
возвращают ошибку диапазона (`bad_request` до backend либо `invalid_range`).

`path` — относительный путь внутри директории прогона (без `..`, без
абсолютных путей); неверный `path` отдаёт ошибку `bad_path`. Вне контекста
чат-сессии (ручной запуск без агент-рана) capability отдаёт
`run_files_unavailable`.

**Состав записи Памяти:**
```go
func RunFilesMemoryWriteTargets() (MemoryWriteTargets, error)
// MemoryWriteTargets{WritableCount int; Target *MemoryWriteTarget{MountPath, TargetID}; Interactive bool}
```

Сколько папок Памяти текущая сессия может менять — по тому же серверному
резолверу, что авторизует мутации Памяти. `Target` заполнен только при
`WritableCount == 1`: `MountPath` — путь для сообщения пользователю,
`TargetID` — непрозрачный стабильный ID папки (hex SHA-256, свой у каждого
навыка) для сверки с checkpoint. `Interactive=false` — у рана нет канала
ввода (расписание, headless). Вызывайте до чтения данных, которые будут
сохранены в Память. Ошибки: `run_files_unavailable`, `run_files_forbidden`,
`run_files_backend_error`, `capability_not_configured`.

**Каталог своих файлов:**
```go
func RunFilesPrefix() (RunFilesPrefixResult, error)
// RunFilesPrefixResult{Path: "skills/<бандл>/", WorkspacePath: "/workspace/skills/<бандл>/"}
```

Где лежат файлы, которые навык записал через `artifact`. Каталог назван по
бандлу, под которым навык **вызван**: у копии это `skills/p.<профиль>.<имя>/`,
у навыка организации — `skills/t.<организация>.<имя>/`. Имя из собственного
кода навыка с этим каталогом не совпадает, поэтому путь из него не собирают:

- записали файл в этом вызове — берите путь из
  `ArtifactPutWithResult(...).WorkspacePath` (или из результата
  `ArtifactFetch`);
- нужно прочитать или найти в `RunFilesList` свой файл из прошлого вызова —
  спросите каталог у `RunFilesPrefix()`. `Path` — форма для `run_files`,
  `WorkspacePath` — путь, который видит агент.

Операция файлов не создаёт и не читает. Ошибки: `no_workspace` — вызов вне
чат-сессии, `path_invalid` — под этим именем бандла запись невозможна. Каталог
спрашивают один раз за вызов инструмента.

Имя бандла в ответе несёт идентификатор профиля (у копии) или организации (у
навыка организации). Это идентификаторы, а не секреты: тот же каталог приходит
в `WorkspacePath` записи и виден в путях `RunFilesList`.

---

## `email`

**Конфигурация манифеста:** обязателен `conn_from` — имя settings-группы
навыка с параметрами подключения (`imap_host`, `smtp_host`, `login`) и
секретом `password` (см. `settings` выше и раздел `Settings` в `manifest.md`).
Если эта группа объявлена `repeatable`, навык держит несколько равноправных
ящиков: `EmailArgs.ConnectionID` выбирает ящик, операция `list_accounts`
перечисляет их, а идентификатор письма привязан к аккаунту
(`m1.<instance_id>|<folder>:<uidvalidity>:<uid>`) и проверяется до сетевого
подключения — чужой идентификатор отклоняется кодом `email_wrong_account`.
```yaml
capabilities_required:
  - name: email
    config:
      conn_from: mail
```

**Типы:**
```go
type EmailArgs struct {
    Op          string   `json:"op"`
    Folder      string   `json:"folder,omitempty"`
    ID          string   `json:"id,omitempty"`
    IDs         []string `json:"ids,omitempty"`
    Part        int      `json:"part,omitempty"`
    Limit       int      `json:"limit,omitempty"`
    UnreadOnly  bool     `json:"unread_only,omitempty"`
    From        string   `json:"from,omitempty"`
    Text        string   `json:"text,omitempty"`
    Since       string   `json:"since,omitempty"`
    Before      string   `json:"before,omitempty"`
    To          []string `json:"to,omitempty"`
    Cc          []string `json:"cc,omitempty"`
    Subject     string   `json:"subject,omitempty"`
    Body        string   `json:"body,omitempty"`
    InReplyToID string   `json:"in_reply_to_id,omitempty"`
    ToFolder    string   `json:"to_folder,omitempty"`
    Seen        *bool    `json:"seen,omitempty"`
}
```

**Сигнатура обёртки:**
```go
func Email(args EmailArgs) (json.RawMessage, error)
```

Единая обёртка на все операции почты, различаемые полем `Op`: `check`,
`list_folders`, `list_messages`, `search`, `read_message`,
`fetch_attachment`, `set_flags`, `move`, `delete`, `send`, `save_draft`. Результат — сырой
`json.RawMessage`, гость декодирует его в свою op-специфичную структуру.
Подключение (IMAP/SMTP хосты, логин, пароль) резолвится host-side из
действующего экземпляра settings-группы `conn_from` — тем же путём, что
`hosts_from_params` у `http`; в WASM-гость креды не попадают.

Протокол: TLS обязателен (implicit TLS на портах 993/465, STARTTLS на
143/587), разрешены только эти четыре порта назначения, каждый вызов
открывает отдельное соединение (stateless). Чтение (`list_messages`,
`read_message`, `fetch_attachment`, `search`) использует только
`BODY.PEEK[]`/`ENVELOPE` — флаг `\Seen` не трогает; изменить его может только
`set_flags`. Лимиты: тело письма в `read_message` — 16 KiB, окно
`BODY.PEEK[]` при чтении — 1 MiB, вложение — 3 MB (после base64 укладывается
в общий кэп ответа capability 5 MiB).

`save_draft` сохраняет MIME-письмо через IMAP APPEND с флагом `\Draft`.
Обязателен непустой `body`; для нового письма `to` и `subject` можно заполнить
позже. `in_reply_to_id` задаёт исходное письмо выбранного аккаунта: сервер
строит цепочку ответа, а непустые `to`/`subject` заменяют вычисленные значения.
`cc` и вложения задаются явно. `folder` выбирает существующую папку; без неё
используется однозначная папка черновиков. Успех возвращает `saved: true`,
`sent: false`, `folder`, `message_id` (RFC Message-ID), `to`, `subject` и
`connection_id`. Для чтения черновика получи mailbox ID через `list_messages`.
При `draft_failed` с `folder`/`message_id` в деталях проверь наличие письма
перед повтором: подтверждение сохранения могло потеряться.

`send` укладывает SMTP-сессию в дедлайн вызова с резервом на копию и возврат
результата; без окна отправки письмо не отправляется (`send_failed`). Успех
возвращает `sent: true`, `message_id`, `appended_to_sent`, `to`, `subject` и
`connection_id`; копия в Отправленные повторяется в ограниченном бюджете (до
трёх попыток), и capability добавляет не больше одной своей копии. При
`appended_to_sent: false` есть `warning` — текст для модели: письмо уже
отправлено, а копии capability в Отправленных может не быть (сохранение не
удалось или не подтверждено); при отказе сервера на APPEND — ещё
`sent_copy_status` (например `NO [OVERQUOTA]`). `send_unconfirmed` (details
`message_id`) — сервер не подтвердил конец DATA до срока: письмо могло уйти.
SMTP повторно не вызывается.

Коды ошибок: `email_config_invalid` (не задан/битый `conn_from` или
недоступен settings-backend), `email_not_configured` (settings-группа не
заполнена), `auth_failed`, `connection_failed`, `folder_not_found`,
`message_not_found` (в т.ч. смена UIDVALIDITY), `attachment_too_large`,
`send_failed`, `send_unconfirmed`, `draft_failed`, `draft_folder_ambiguous`,
`bad_input`.

---

## `caldav`

**Конфигурация манифеста:** обязателен `conn_from` — имя settings-группы
навыка с параметрами подключения (`login`, `server`, `timezone`, `work_hours`)
и секретом `password`. Группа объявляется `scopes: [profile]`.
```yaml
capabilities_required:
  - name: caldav
    config:
      conn_from: calendar_conn
```

**Запрет совмещения.** Бандл, любой инструмент которого объявляет `caldav`
(как и `email`/`carddav`/`webdav`), **не может** объявлять `settings` или
`secret` ни в одном инструменте — иначе гость прочёл бы расшифрованный пароль
группы. Правило энфорсит валидатор манифеста.

**Типы:**
```go
// CaldavEvent — черновик для create_event/update_event. RRULE/VALARM хост
// собирает из этих перечислимых полей; произвольную RRULE-строку от гостя не
// принимает. Для update_event непустые поля заменяют текущее значение;
// очистка поля (и переключение AllDay) в этой версии не поддержаны. Repeat и
// Reminder используют явное "none", а не пустую строку.
type CaldavEvent struct {
    Title       string   `json:"title,omitempty"`
    Start       string   `json:"start,omitempty"` // "YYYY-MM-DD HH:MM", "YYYY-MM-DD" (весь день) или якорь
    End         string   `json:"end,omitempty"`
    AllDay      bool     `json:"all_day,omitempty"`
    Repeat      string   `json:"repeat,omitempty"`       // none|daily|weekdays|weekly|monthly|yearly
    RepeatUntil string   `json:"repeat_until,omitempty"` // YYYY-MM-DD
    RepeatCount int      `json:"repeat_count,omitempty"`
    Reminder    string   `json:"reminder,omitempty"` // none|10m|15m|30m|1h|1d
    Location    string   `json:"location,omitempty"`
    Attendees   []string `json:"attendees,omitempty"`
    Description string   `json:"description,omitempty"`
    CalendarID  string   `json:"calendar_id,omitempty"`
}

// CaldavArgs — единый конверт аргументов на все op capability caldav.
// Пустой Calendars означает ВСЕ календари (частичное чтение молча теряло бы
// встречи). From/To принимают формат CaldavEvent.Start плюс якоря
// today|tomorrow|this_week|next_week|+Nh|+Nd. Limit/Cursor работают в паре с
// полями truncated/next_cursor результата.
type CaldavArgs struct {
    Op          string       `json:"op"`
    Calendars   []string     `json:"calendars,omitempty"`
    From        string       `json:"from,omitempty"`
    To          string       `json:"to,omitempty"`
    Limit       int          `json:"limit,omitempty"`
    Cursor      string       `json:"cursor,omitempty"`
    Query       string       `json:"query,omitempty"`
    ID          string       `json:"id,omitempty"`
    Scope       string       `json:"scope,omitempty"` // instance|series
    Event       *CaldavEvent `json:"event,omitempty"`
    DurationMin int          `json:"duration_min,omitempty"`
}
```

**Сигнатура обёртки:**
```go
func Caldav(args CaldavArgs) (json.RawMessage, error)
```

Единая обёртка на все операции календаря, различаемые полем `Op`: `check`,
`list_calendars`, `list_events`, `find_events`, `get_event`, `create_event`,
`update_event`, `delete_event`, `find_free_slots`. Результат — сырой
`json.RawMessage`, гость декодирует его в свою op-специфичную структуру.
Подключение (адрес сервера, логин, пароль) резолвится host-side из
действующего экземпляра settings-группы `conn_from` — тем же путём, что
`hosts_from_params` у `http`; в WASM-гость креды не попадают.

Семантика, о которой должен знать автор навыка:

- **`create_event` идемпотентен.** Повторный вызов с теми же полями не создаёт
  дубль и не возвращает ошибку: результат содержит `created:false` с тем же
  `id` (дедуп через `GET` детерминированного пути; UID и путь ресурса генерирует
  хост). Намеренно создать второе событие с полностью совпадающими полями
  нельзя, пока не изменено хоть одно поле.
- **`update_event` — частичное обновление.** Только непустые поля черновика
  заменяют текущее значение; пустое поле оставляет прежнее. Очистить поле или
  переключить `AllDay` этой версией нельзя.
- **Приглашения не рассылаются.** `Attendees` попадают в событие (`ATTENDEE`),
  но письма-приглашения провайдер не отправляет, а ответить на чужое
  приглашение через навык нельзя — опишите это в тексте инструмента.
- **Охват повторяющихся** задаётся `Scope`: `instance` (этот экземпляр) или
  `series` (вся серия). Охват «этот и последующие» не поддержан — вернётся
  `unsupported`.
- **Своё «сейчас» не выдумывайте:** `check` и `list_events` возвращают
  локальные дату/время пользователя (`local_now`) — берите их, а не системную
  дату в UTC.
- **Явно указанный сервер тоже перебирает фолбэк-пути.** `server` в
  `conn_from` — это не единственный URL: помимо введённого адреса discovery
  пробует на том же хосте `/.well-known/caldav`, `/caldav/` и `/dav/` (тот же
  порядок, что и для сервера, определённого по логину), прежде чем вернуть
  ошибку. Автору навыка не нужно просить пользователя подбирать точный путь
  вручную — достаточно адреса хоста.

Коды ошибок (`EnvError`): `caldav_not_configured` (группа не заполнена —
покажите форму настроек), `caldav_config_invalid` (не задан/битый `conn_from`
или недоступен settings-backend), `bad_input` (битый `id` — возвращается **до**
сетевого запроса), `auth_failed`, `auth_sso_required`, `exchange_server`
(сервер требует Windows-интегрированную аутентификацию или отдаёт OWA —
похоже на Microsoft Exchange, у которого нет CalDAV; направьте пользователя на
навык «Microsoft Exchange»), `server_not_found`, `host_blocked`, `tls_error`,
`connection_failed`, `rate_limited` (поле `retry_after`; не повторяйте
автоматически), `not_found`, `forbidden`, `conflict` (ETag не совпал —
параллельное изменение), `too_large`, `unsupported`, `timezone_unknown`,
`provider_error`. Повтор создания — не ошибка: результат `created:false`, а не
`EnvError` (кода `already_exists` capability не эмитит).

---

## `exchange`

**Конфигурация манифеста:** обязателен `conn_from` — имя settings-группы
навыка с параметрами подключения (`server`, `login`) и секретом `password`.
Имя параметра — `server` (не `ews_url`): capability переиспользует общий
резолвер подключения `resolveDavConn`, которым также пользуются
`caldav`/`carddav`/`webdav`; пользователю в форме настроек он показан как
«Адрес EWS».
```yaml
capabilities_required:
  - name: exchange
    config:
      conn_from: exchange_conn
```

**Запрет совмещения.** Бандл, любой инструмент которого объявляет `exchange`
(как и `email`/`caldav`/`carddav`/`webdav`), **не может** объявлять `settings`
или `secret` ни в одном инструменте — иначе гость прочёл бы расшифрованный
пароль группы. Правило энфорсит валидатор манифеста.

**Типы:**
```go
// ExchangeArgs — единый конверт аргументов на все op capability exchange.
// Поля побайтово совпадают с EmailArgs, кроме пяти календарных полей ниже
// (Start/End/Location/Attendees/AllDay) — у email им соответствия нет: обе
// capability намеренно делят wire-контракт, это закреплено parity-тестом на
// стороне mcphub.
type ExchangeArgs struct {
    Op          string   `json:"op"`
    Folder      string   `json:"folder,omitempty"`
    ID          string   `json:"id,omitempty"`
    IDs         []string `json:"ids,omitempty"`
    Part        int      `json:"part,omitempty"`
    Limit       int      `json:"limit,omitempty"`
    UnreadOnly  bool     `json:"unread_only,omitempty"`
    From        string   `json:"from,omitempty"`
    Text        string   `json:"text,omitempty"`
    Since       string   `json:"since,omitempty"`  // calendar_list_events: начало окна; search: нижняя граница даты письма — YYYY-MM-DD
    Before      string   `json:"before,omitempty"` // calendar_list_events: конец окна (включительно); search: верхняя граница даты письма — YYYY-MM-DD
    To          []string `json:"to,omitempty"`
    Cc          []string `json:"cc,omitempty"`
    Subject     string   `json:"subject,omitempty"`
    Body        string   `json:"body,omitempty"`
    InReplyToID string   `json:"in_reply_to_id,omitempty"`
    ToFolder    string   `json:"to_folder,omitempty"`
    Seen        *bool    `json:"seen,omitempty"`
    Start       string   `json:"start,omitempty"` // RFC3339 со смещением; для AllDay — голая дата YYYY-MM-DD
    End         string   `json:"end,omitempty"`   // формат как у Start
    Location    string   `json:"location,omitempty"`
    Attendees   []string `json:"attendees,omitempty"` // email-адреса обязательных участников
    AllDay      bool     `json:"all_day,omitempty"`   // событие на весь день — Start/End как голые даты
}
```

**Сигнатура обёртки:**
```go
func Exchange(args ExchangeArgs) (json.RawMessage, error)
```

Единая обёртка на все операции почты и календаря, различаемые полем `Op`:
`check`, `list_folders`, `list_messages`, `search`, `read_message`,
`fetch_attachment`, `set_flags`, `move`, `delete`, `send`,
`calendar_list_events`, `calendar_get_event`, `calendar_create_event`,
`calendar_update_event`, `calendar_delete_event`. Результат — сырой
`json.RawMessage`, гость декодирует его в свою op-специфичную структуру.
Подключение (адрес EWS, логин, пароль) резолвится host-side из действующего
экземпляра settings-группы `conn_from` — тем же путём, что `hosts_from_params`
у `http`; в WASM-гость креды не попадают. Протокол — SOAP/XML
(`Exchange2010_SP2`), аутентификация Basic с автопереходом на NTLMv2 по ответу
401; только HTTPS.

Календарные операции (`calendar_*`), по одной строке на op:

- **`calendar_list_events`** — `FindItem` с `CalendarView`; окно `since`/
  `before` не длиннее 62 дней, `limit` не больше 50.
- **`calendar_get_event`** — `GetItem` по `id`; в отличие от списка включает
  тело события и участников.
- **`calendar_create_event`** — `CreateItem`; при непустом `attendees`
  рассылает приглашения участникам (`SendToAllAndSaveCopy`).
- **`calendar_update_event`** — `UpdateItem`, частичное обновление: меняются
  только переданные поля, остальные остаются как есть.
- **`calendar_delete_event`** — `DeleteItem`; событие уходит в «Удалённые»
  (`MoveToDeletedItems`) и участникам рассылаются отмены
  (`SendToAllAndSaveCopy`).

Три осознанных отличия от `Email`, о которых должен знать автор навыка:

- **`check` — одноканальный.** Результат всегда ровно
  `{"ok":bool,"folders":int,"detail":string}` — у EWS один канал, а не
  IMAP+SMTP, поэтому нет `imap_ok`/`smtp_ok`/`imap_detail`/`smtp_detail`.
- **У папок нет ключа `delim`** — IMAP-разделитель иерархии, в EWS папки
  адресуются непрозрачным `FolderId`, аналога нет.
- **`send` не возвращает `appended_to_sent`** — копию в «Отправленные» кладёт
  сам сервер (`CreateItem` с `MessageDisposition="SendAndSaveCopy"`), в
  отличие от `email`, которому приходится класть копию отдельным IMAP APPEND
  и поэтому отчитываться, удался ли он. **`message_id` в результате `send` у
  `exchange` — всегда пустая строка**, в отличие от `email`, где он реальный:
  `CreateItem` с `SendAndSaveCopy` возвращает пустой `<m:Items/>`, и взять
  идентификатор отправленного письма неоткуда. Не закладывайся на него для
  адресации письма или склейки цепочки — для ответа в цепочку передавай
  `in_reply_to_id` с `id` исходного письма, а `InternetMessageId` подставит
  сама capability.

Чтение (`list_messages`, `read_message`, `fetch_attachment`, `search`) не
меняет прочитанность письма — это держится устройством протокола (`IsRead`
меняет только `UpdateItem`, вызываемый из `set_flags`), а не соглашением
навыка. Роль папки `archive` не поддерживается: валидного
`DistinguishedFolderId` для неё нет. Лимиты — те же, что у `email`: тело
письма в `read_message` — 16 KiB, вложение — 3 MB.

Коды ошибок: `exchange_config_invalid` (не задан/битый `conn_from` или
недоступен settings-backend), `exchange_not_configured` (settings-группа не
заполнена), `auth_failed` (сервер отклонил и Basic, и NTLM),
`connection_failed`, `folder_not_found`, `message_not_found`,
`event_not_found` (только у `calendar_*` op), `attachment_too_large`,
`send_failed`, `bad_input`.

---

## `carddav`

Самостоятельный host-доступ к CardDAV: `Carddav(CarddavArgs)` возвращает JSON.
Подключение разрешается заново на каждом вызове из settings-группы инструмента:

```yaml
capabilities_required:
  - name: carddav
    config:
      conn_from: contacts_conn
```

Группа объявляет обязательный строковый `login`, необязательный строковый
`server` и обязательный секрет `password`; встроенный навык `contacts`
использует scope `profile`/`org`. Бандл с CardDAV проходит общий запрет на
capabilities `settings`/`secret`: пароль получает только host. Форму
подключения открывает `open_secrets_ui` с группой `contacts_conn`.
HTTPS обязателен; discovery использует явно заданный endpoint либо
`_carddavs._tcp` SRV/TXT, `/.well-known/carddav` и корень сервера. Применяется
общая DAV-политика SSRF и передачи credentials при redirect; discovery следует
перенаправлениям только внутри origin текущего кандидата. Внутренние IP
не разрешены; WebDAV allowlist не распространяется на CardDAV.
Запросы к уже обнаруженному ресурсу — GET и REPORT карточек, PUT и DELETE —
завершаются кодом `redirected` при любом перенаправлении: пароль, запрос и тело
карточки остаются на обнаруженном ресурсе, второй запрос не выполняется, а
результат чужого адреса не принимается. Ответ `search_contacts` ограничен
768 КиБ: лишние контакты отбрасываются с `truncated: true`. Locator не длиннее
8 КиБ: книга с более длинным адресом не попадает в область, а контакт с таким
именем ресурса пропускается как `truncated`.
Пути с неоднозначным повторным percent-кодированием исключаются из discovery.
Это ограничение затрагивает и буквальные имена с последовательностью вида `%2A`
(например, `50%2Aoff`); такую книгу нужно переименовать на сервере.

| `op` | Аргументы и результат |
|---|---|
| `check` | `{ok,address_books,connection_fingerprint,account:{login,server,scope}}` |
| `list_address_books` | `{address_books:[{id,name,writable}],truncated,detail}` |
| `search_contacts` | `query?`, `book_id?`, `limit?` → `{contacts,count,truncated,detail}`; общий limit 20, максимум 100 |
| `get_contact` | `id` → `{contact:{id,book_id,...}}` со свежим снимком; карточка, чей JSON не помещается в бюджет ответа, даёт `too_large` |
| `create_contact` | `book_id`, `request_id`, `contact`, `expected_connection_fingerprint` → `{created:true,id}` |
| `update_contact` | `id`, `patch`, `expected_connection_fingerprint` → `{updated:true,id}` |
| `delete_contact` | `id`, `expected_connection_fingerprint` → `{deleted:true}` |

Отображаемое имя на чтении необязательно: провайдер вправе хранить контакт с
пустым `FN`, и такая карточка остаётся доступной для поиска, чтения и правки.
Запись имя требует — создание и очистка `full_name` отвергаются как `bad_input`.

`contact` содержит `full_name`, `name:{family,given,additional,prefix,suffix}`,
`organization` (массив компонентов), `title`, `birthday`, `note`, `emails` и
`phones` (массивы `{value,types?}`). В `patch` отсутствующее поле сохраняется;
явное пустое значение очищает поле. Изменение `name` пересчитывает `full_name`,
если он не передан явно. Для emails/phones индекс начинается с нуля:
`{index,value?,types?}` изменяет значение, `{index,delete:true}` удаляет,
`{value,types?}` добавляет. Индексы относятся к прочитанному снимку.
Повторные скалярные свойства показываются и изменяются по первому вхождению;
остальные варианты сохраняются. Поиск учитывает все FN и ORG.
Для дня рождения без года vCard 4.0 принимает `--MMDD` и ввод `--MM-DD`;
vCard 3.0 требует полную дату.

Перед записью guest показывает учётную запись, книгу и изменения через
`request_input`. Host сверяет fingerprint с текущим подключением. ID привязан
к профилю, группе подключения, логину, серверу, области настроек и обнаруженной
книге; это locator, а не разрешение доступа. ID содержит обратимо кодированный
путь и ETag, поэтому его следует обрабатывать как контактные данные.
Create в `contacts` вычисляет токен SHA-256 из типизированных данных
подтверждённого черновика и ID книги: повтор отдельного вызова с теми же
данными сохраняет токен. Host использует `If-None-Match: *`; update/delete — GET и сильный ETag исходного снимка,
затем `If-Match`. При конфликте нужен новый снимок и подтверждение.
После успешной записи без ETag повторное чтение получает новую версию.

Новые карточки — vCard 3.0 (включая N) либо 4.0, если книга принимает только
4.0. Изменения сохраняют неизвестные свойства, параметры и сгруппированные
строки; URI-TEL vCard 4.0 остаётся URI. Неподдерживаемые charset/encoding/value
правимых свойств дают `unsupported` до записи; параметры остальных свойств
сохраняются непрозрачно. Карточка ограничена 256 KiB; search делит бюджет
8 MiB и дедлайн между книгами. Серверный 507, достижение лимита и непросмотренные
книги обозначаются `truncated`. Неподдерживаемые или слишком большие карточки
пропускаются с `truncated` и пояснением в `detail`, сохраняя доступные совпадения.
Пустой корректный REPORT не запускает fallback;
обнаруженный ответ вне фильтра допускает один ограниченный локальный поиск.

Поиск сначала просит сервер отфильтровать сам — `addressbook-query` с
`i;unicode-casemap`. Сервер вправе такого отчёта не иметь: RFC 3253 называет
отказ предусловием `DAV:supported-report` на 403, менее аккуратные реализации
отвечают 400, 405 или 501. Тогда книга читается иначе: `PROPFIND Depth:1`
перечисляет её членов, `addressbook-multiget` батчами по 50 забирает карточки,
отбор выполняет то же локальное сравнение. Лимит членов — 100, бюджеты ответа
и locator те же. Если сервер не поддерживает и multiget, поиск отвечает
`unsupported`, а не пустой выдачей. Тела REPORT собираются с префиксами
`D:`/`C:` и xml-декларацией: форму с переобъявлением default namespace часть
серверов не разбирает.

Неизвестный `book_id` при создании возвращает не отказ, а список доступных
книг с `needs_book_selection`: списка книг у навыка нет, и отказ по правам был
бы тупиком. `forbidden` остаётся, когда записываемых книг нет вовсе; у
существующей карточки книга берётся из её снимка и выбору не подлежит.

Ошибки настройки: `carddav_not_configured`, `carddav_config_invalid`. Второй
код отвечает и на несколько настроенных подключений в группе: контакты
работают с одним, и выбор делает человек, а не capability.
Остальные коды используют DAV-контракт: `bad_input`, `auth_failed`, `forbidden`,
`not_found`, `already_exists`, `conflict`, `unsupported`, `too_large`,
`server_not_found`, `host_blocked`, `tls_error`, `connection_failed`,
`redirected`, `rate_limited`, `provider_error`. Поля trace — только `op`, `code`, `status`,
`duration_ms`; пароль, карточки, URL и ID в trace/log не передаются.

Проверенные серверы: Radicale 3.5.10 и Яндекс, Basic по HTTPS в продукте.
Radicale закреплён воспроизводимым smoke `scripts/dav-probe/smoke-carddav.sh`:
временный локальный контейнер и синтетический аккаунт, HTTP preconditions
сверяет независимый клиент, `--corpus-only` запускает независимый vobject
oracle. Яндекс подтверждён живым подключением и идёт через путь без
`addressbook-query`; автоматического прогона у него нет, ответы его протокола
закреплены фикстурой. Поддержка прочих серверов не следует автоматически из
совместимости с CalDAV.

## `webdav`

Host-side доступ к файлам на WebDAV-сервере пользователя (Nextcloud, ownCloud,
Synology, корпоративные серверы с Basic-аутентификацией по HTTPS). Логин и
пароль резолвит хост из settings-группы; в гость они не попадают — гость
оперирует только относительными путями и байтами файлов.

**Конфигурация манифеста:** обязателен `conn_from` — имя settings-группы с
параметрами подключения (`login`, `server`) и секретом `password`.
Необязателен `allowlist_from` — имя **системной** группы, в которой
администратор контура перечисляет внутренние хосты, разрешённые навыку. Без
`allowlist_from` capability работает по строгой политике: адрес во внутренней
сети отклоняется. Других ключей конфигурации нет.

```yaml
capabilities_required:
  - name: webdav
    config:
      conn_from: webdav_conn
      allowlist_from: webdav_hosts
```

Форма групп (проверяется валидатором манифеста):

```yaml
settings:
  - group: webdav_conn
    title: "Подключение к WebDAV-серверу"
    scopes: [profile, org]
    params:
      - { name: login,  type: string, required: true, title: "Логин" }
      - { name: server, type: string, required: true, title: "Адрес сервера" }
    secrets:
      - { name: password, required: true, title: "Пароль приложения" }
  - group: webdav_hosts
    title: "Внутренние WebDAV-серверы (allowlist администратора)"
    scopes: [system]          # ровно [system] и ничего больше
    params:
      - { name: allowed_hosts, type: string, title: "Разрешённые хосты и подсети" }
```

`allowlist_from` обязан называть группу, отличную от `conn_from`: пароль живёт
в профильной/организационной группе, а сетевой allowlist — только в системной,
которую редактирует администратор контура.

**Запрет совмещения.** Бандл, любой инструмент которого объявляет `webdav`
(как и `email`/`caldav`/`exchange`), **не может** объявлять `settings` или
`secret` ни в одном инструменте — иначе гость прочёл бы расшифрованный пароль
группы. Правило энфорсит валидатор манифеста.

**Типы:**
```go
// WebdavArgs — единый конверт аргументов на все op capability webdav.
// Path и Dest — пути относительно базы, заданной параметром server
// ("Документы/Отчёт.xlsx"); DataB64 несёт байты файла для put (≤ 8 МиБ после
// декодирования), get отвечает полем data_b64. Limit/Cursor работают в паре с
// полями truncated/next_cursor результата; MaxDepth ограничивает find.
// ExpectedConnectionFingerprint связывает запись с предшествующим check.
type WebdavArgs struct {
    Op                            string `json:"op"`
    Path                          string `json:"path,omitempty"`
    Dest                          string `json:"dest,omitempty"`
    DataB64                       string `json:"data_b64,omitempty"`
    Overwrite                     bool   `json:"overwrite,omitempty"`
    Limit                         int    `json:"limit,omitempty"`
    Cursor                        string `json:"cursor,omitempty"`
    Query                         string `json:"query,omitempty"`
    MaxDepth                      int    `json:"max_depth,omitempty"`
    ExpectedConnectionFingerprint string `json:"expected_connection_fingerprint,omitempty"`
}

// WebdavEntry — один файл или папка в ответе list/stat/find.
type WebdavEntry struct {
    Name        string `json:"name"`
    Path        string `json:"path"`
    IsDir       bool   `json:"is_dir"`
    Size        int64  `json:"size"`
    Modified    string `json:"modified,omitempty"`
    ContentType string `json:"content_type,omitempty"`
    ETag        string `json:"etag,omitempty"`
}
```

**Сигнатуры обёрток:**
```go
func Webdav(args WebdavArgs) (json.RawMessage, error)
func WebdavPutBytes(path string, data []byte, overwrite bool, expectedConnectionFingerprint string) (json.RawMessage, error)
func WebdavGetBytes(path string) (name string, data []byte, contentType string, err error)
```

`Webdav` — единая обёртка на все операции, различаемые полем `Op`; результат
гость декодирует в свою op-специфичную структуру. `WebdavPutBytes` и
`WebdavGetBytes` избавляют навык от ручного base64.

Перед изменяющим op передайте fingerprint ответа `check` в
`expected_connection_fingerprint`. Host заново разрешит настройки и вернёт
`connection_changed` до сетевого запроса, если за время подтверждения
изменились база сервера, область или логин.

Capability принимает только href, которые можно однозначно вернуть в следующий
запрос: wire-форма зарезервированных байтов должна совпадать с формой
request-кодека. Например, имя `+` сервер должен отдавать как `%2B`; literal `+` в
provider-authored href отбрасывается, потому что кодек запроса построил бы
другой wire-адрес. Регистр percent-encoding и encoding незарезервированных
символов на идентичность не влияют.

| `Op` | Аргументы | Результат |
|---|---|---|
| `check` | — | `ok`, `writable`, `server_host`, `source_scope` (profile/org — источник настроек), `login`, `connection_fingerprint` |
| `list` | `path`, `limit` (по умолчанию 100, потолок 500), `cursor` | `entries[WebdavEntry]`, `truncated`, `next_cursor` |
| `stat` | `path` | одна запись `WebdavEntry` либо `not_found` |
| `find` | `query` (подстрока имени, регистронезависимо), `path`, `max_depth` (по умолчанию 3, потолок 5) | `entries`, `truncated` |
| `get` | `path` | `name`, `size`, `content_type`, `data_b64` |
| `put` | `path`, `data_b64`, `overwrite` | `created` (финальный 201) / `overwritten` (200/204), `size`, `etag` при наличии |
| `mkcol` | `path` | `created`; существующий путь → `already_exists`; нет родительской папки → `not_found` |
| `move` | `path`, `dest` | `moved`; занятое имя → `already_exists` |
| `copy` | `path`, `dest` | `copied`; занятое имя → `already_exists` |
| `delete` | `path` | `deleted`; отсутствующий путь → `not_found` |

Каждый ответ несёт трассу `trace{host, status, duration_ms, requests}` — её же
capability кладёт в `Err.Details` при отказе; логин, пути и имена файлов в
host-логи не попадают.

Успех мутаций определяется по контракту конкретного WebDAV-метода, а не по
любому 2xx. Статус 202, в том числе у члена 207 Multi-Status, означает только
приём запроса и возвращается как `provider_error`, а не как выполненная запись.

Лимиты: тело любой операции — 8 МиБ (файл больше отвечает `too_large`), `list`
— 100 записей по умолчанию и 500 максимум, `find` — глубина 3 по умолчанию и 5
максимум, не более 500 результатов, 5 000 обнаруженных элементов и 200
PROPFIND-запросов. Корзины у capability нет: `delete` удаляет безвозвратно,
поэтому изменяющий tool должен поставить перед вызовом рубеж `request_input`;
одного согласия текстом в чате недостаточно. Публичных ссылок и поиска по
содержимому файлов нет.

Коды ошибок (`EnvError`): `webdav_not_configured` (группа не заполнена —
покажите форму настроек), `webdav_config_invalid` (не задан/битый `conn_from`,
пустой `server` или недоступен settings-backend), `bad_input` (недопустимый
путь — возвращается **до** сетевого запроса), `auth_failed`,
`auth_sso_required`, `server_not_found`, `host_blocked`, `tls_error`,
`connection_failed`, `rate_limited`, `not_found`, `forbidden`,
`already_exists`, `too_large`, `unsupported` (сервер не принимает Basic —
Digest/Negotiate/Bearer-only — либо не поддерживает операцию),
`connection_changed` (подключение сменилось после подтверждения),
`provider_error`.

**Безопасность.** Пароль уходит только методом Basic и только по HTTPS, только
на точный origin (хост и порт) из `server`. Capability не следует редиректам:
любой 3xx завершается `redirected` без второго запроса. Адреса во внутренней сети и
прочие special-use диапазоны запрещены по умолчанию;
их открывает администратор контура двумя условиями сразу — переменной
`MCPHUB_WEBDAV_ALLOW_PRIVATE_HOSTS` в контуре и записями `allowed_hosts` в
системной группе `allowlist_from` (имена хостов и CIDR через запятую, пробел
или перевод строки). Отказ выглядит как `host_blocked` — объясните
пользователю, что сервер нужно внести в allowlist навыка. Allowlist может
открыть только loopback, RFC1918/ULA и CGNAT; metadata, documentation,
benchmark, reserved и transition-адреса остаются закрыты. Невалидная запись
логируется фиксированным reason-кодом без её сырого значения.

---

## Общие замечания

- Обёртка в `mcphub_gen.go` генерируется только для capabilities, объявленных
  в `capabilities_required` хотя бы одного инструмента.
- Вызов undeclared capability возвращает ошибку `capability_not_declared`.
- Операторы могут ограничить число вызовов capability за один invoke через
  `MCPHUB_CAPABILITY_CALL_LIMITS_JSON`. При превышении лимита `cap_call` возвращает
  `capability_call_limit_exceeded` — это бизнес-ошибка, не сбой; завершите задачу
  с тем, что есть.
- `mcphub_gen.go` помечен `// Code generated ... DO NOT EDIT`; перегенерируйте
  командой `skillgen gen` после любого изменения `capabilities_required`.


### Потоковая загрузка artifact.fetch

`artifact` с `op=fetch` скачивает файл прямо в рабочую папку текущей сессии,
минуя лимит ответа гостевого `http`. Доступ к сессии проверяется до записи.
Без config действует управляемый администратором `provider.base_url` в
system scope. Для API с динамическим файловым хостом инструмент может явно
объявить оба поля:

```yaml
- name: artifact
  config:
    fetch_allow_host_suffixes: [amocrm.ru, amocrm.com, kommo.com]
    fetch_max_bytes: 20000000
```

Суффиксы проверяются по границе DNS-имени; wildcard и произвольные ключи
конфигурации отклоняются. Предел — целое число от 1 до 268435456 байт.
Resolver удаляет гостевые `__fetch_allowed_host`/`__fetch_max_bytes` и
закрепляет конкретный HTTPS-хост и предел из манифеста. Capbackend передаёт
`MaxBytes` в штатный потоковый writer. Проверяются как `Content-Length`, так
и фактическое тело; меньший предел платформы и квота папки сохраняют силу.
Редиректы на другой хост, понижение HTTPS и приватные IP блокируются.
Секретный заголовок передаётся только закреплённому хосту.

В amoCRM документ сначала проверяется на принадлежность выбранной сделке,
а ссылка скачивания — на совпадение с файловым хостом аккаунта. Модель получает
путь рабочей папки и метаданные без токена или подписанного URL. Журнал
создания и загрузки использует атомарный KV CAS с изоляцией профиля и
подключения; неопределённый исход не разрешает слепой повтор записи.

## `telegram_user`

Первопартийный tg-user вызывает `TelegramUser(json.RawMessage)` с плоским
JSON `{ "op": "history", "chat_ref": "…" }`. Секретная сессия и байты файлов
остаются на хосте. Capability принимает identity и установку из подписанного
контекста; доступен установленному tg-user в личном профиле.

Чтение использует connect/status/list_chats/get_chat/history/get_messages/search/download.
Запись сначала prepare с action, затем обычный RequestInput с полученным
confirmation и execute только с operation_id. Результат unknown проверяется
через status; новое действие не создаётся вместо повторной проверки.

Контракты и ограничения: docs/plans/2026-09-21-tg-user-design.md в репозитории Искры.
