# Справочник: паттерны коннектора

Коннектор — навык, который подключается к внешней учётной системе (1С, CRM,
ERP) от имени пользователя/организации: настройки хранят адрес и креды,
инструменты читают/пишут данные источника. Поверх обычной схемы
`manifest.yaml` + `capabilities.md` у коннектора типично повторяются четыре
паттерна: карта знаний источника, авторские сценарии, диагностика
подключения и дружелюбная обработка «подключение ещё не настроено». Здесь
они описаны на эталоне — встроенном бандле `1c-connector`
(`services/skillfactory/embeddedpack/testdata/1c-connector/`).

Источники: `services/skillfactory/knowledgemap/` (типы, лимиты, тул-хендлеры),
`services/skillfactory/sdk/manifest/validate.go` (валидация манифеста),
`services/chat/config/platform_tools.yaml` (контекст-тулы `map_load`/
`map_save`/`map_update`), `services/skillfactory/capbackend/capbackend.go`
(`handleOpenSecretsUI`), и код 1С-коннектора: `.../1c-connector/manifest.yaml`,
`.../source/main.go`, `.../source/mapping.go`.

---

## 1. Карта знаний

Карта знаний — сохранённое между вызовами описание структуры источника
(какие объекты есть, что означают их поля, какие вызовы реально работают).
Строит и обновляет её сам агент по итогам разведки; платформа только хранит и
раздаёт.

### Когда включать

Поставьте `knowledge_map: true` на ту группу настроек, которая описывает
**подключение** (обычно `conn`) — 1С делает это прямо в манифесте:

```yaml
settings:
  - group: conn
    title: "Подключение к 1С"
    scopes: [profile, org]
    required: true
    knowledge_map: true
    params:
      - { name: base_url, type: string, required: true, title: "Адрес публикации", description: "https://host/база — адрес стандартного OData-интерфейса" }
      - { name: username, type: string, required: true, title: "Логин" }
      - { name: write, type: boolean, default: false, title: "Разрешить запись (create/update/post)" }
      - { name: delete, type: boolean, default: false, title: "Разрешить удаление" }
    secrets:
      - { name: password, required: true, title: "Пароль" }
```

`validateKnowledgeMapGroups` (`sdk/manifest/validate.go`) держит инвариант на
уровне валидации манифеста:

```go
func validateKnowledgeMapGroups(groups []SettingsGroup) error {
	kmCount := 0
	for _, g := range groups {
		if !g.KnowledgeMap {
			continue
		}
		kmCount++
		hasUserScope := false
		for _, sc := range g.Scopes {
			if sc == "system" {
				return fmt.Errorf("manifest: settings knowledge_map group %q must not include system scope (map scopes must be a subset of {profile, org})", g.Group)
			}
			if sc == "profile" || sc == "org" {
				hasUserScope = true
			}
		}
		if !hasUserScope {
			return fmt.Errorf("manifest: settings knowledge_map group %q must include profile or org scope", g.Group)
		}
	}
	if kmCount > 1 {
		return fmt.Errorf("manifest: settings: at most one group may set knowledge_map, got %d", kmCount)
	}
	return nil
}
```

Т.е. `scopes` группы с картой — подмножество `{profile, org}` (без `system`),
и на бандл разрешена ровно одна km-группа. **Скоуп карты = скоуп подключения**:
эффективный экземпляр группы резолвится атомарно (personal целиком перекрывает
org), и карта хранится под тем же `(scope, scope_id)` — не бывает org-карты
поверх personal-подключения или наоборот (`knowledgemap.Service.resolveTarget`).
Для org-скоупа писать карту (`map_save`/`map_update`, а также правки из
редактора) может **только администратор организации** — рядовой участник
получает `ErrOrgAdminOnly`; агентский путь резолвит роль живьём на каждый
вызов (`Service.SaveFromAgent`/`UpdateFromAgent`), REST-путь редактора берёт
её из `AuthContext`.

### Схема содержимого

```go
// Field — поле объекта источника. Name — факт источника (read-only в UI),
// Meaning — описательный слой.
type Field struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning,omitempty"`
}

// Object — один объект источника (справочник/документ/регистр…).
type Object struct {
	Resource string  `json:"resource"`
	Category string  `json:"category,omitempty"`
	Purpose  string  `json:"purpose,omitempty"`
	Fields   []Field `json:"fields,omitempty"`
	Notes    string  `json:"notes,omitempty"`
	// Examples — проверенные рабочие вызовы (имя тула + ключевые аргументы),
	// реально выполнившиеся против источника. Описательный слой (редактор
	// вправе менять). См. спеку skills-setup-ux §6.2.
	Examples []string `json:"examples,omitempty"`
}

// Content — содержимое карты (JSONB). SourceFingerprint вычисляет сервер.
type Content struct {
	SourceFingerprint string   `json:"source_fingerprint"`
	Context           string   `json:"context,omitempty"`
	Objects           []Object `json:"objects"`
}
```

`Resource` — факт источника (структурное имя, read-only для редактора);
`Category`/`Purpose`/`Notes`/`Meaning`/`Examples` — описательный слой, который
можно поправить руками в UI без повторной разведки (структурные факты —
`Resource` и набор имён `Fields` — правит только агент, `sameStructure` в
`service.go` блокирует их подмену через `PutFromEditor`).

Лимиты валидации (`knowledgemap/validate.go`, применяются к `map_save`,
`map_update` после мержа и к PUT редактора):

| Лимит | Значение |
|---|---|
| `MaxObjects` | 300 |
| `MaxFieldsPerObject` | 60 |
| `MaxResourceLen` | 200 |
| `MaxCategoryLen` | 64 |
| `MaxPurposeLen` | 512 |
| `MaxMeaningLen` | 512 |
| `MaxNotesLen` | 2048 |
| `MaxContextLen` | 16384 |
| `MaxContentBytes` | 256 KiB (весь `Input`, единый предел на тело map_save и PUT редактора) |
| `MaxExamplesPerObject` | 5 |
| `MaxExampleLen` | 500 |

Переполнение — явная ошибка-инструкция агенту («сократи карту: …»), не
молчаливая обрезка.

### Тулы: map_load / map_save / map_update

Это **платформенные context-тулы** (как `scenario_load`/`scenario_step`) —
доступны любому навыку с `knowledge_map: true` без единой строчки кода в
самом бандле; их yaml-определения — в `services/chat/config/platform_tools.yaml`:

- **`map_load`** — загрузить карту эффективного подключения. `Found: false` —
  не ошибка, а штатная ветка: сервис возвращает `Guidance` — инструкцию
  провести разведку и сохранить карту `map_save` (`noMapGuidance(editable)`
  в `toolhandlers.go`), а если писать некому (org-подключение, вызывающий не
  админ) — не начинать разведку ради заведомо невозможного сохранения.
- **`map_save`** — **полная замена** после разведки: `context` (общие
  сведения/грабли источника) + `objects[]` (`resource`/`category`/`purpose`/
  `fields`/`notes`/`examples`). Скоуп и `source_fingerprint` определяет
  сервер — агент их не присылает («не требуй от LLM лишнего»).
- **`map_update`** — **точечный опыт** без пересылки всей карты:
  `objects_upsert` (мерж по `resource` — переданные поля заменяют,
  отсутствующие сохраняются; `fields`/`examples` заменяются целиком, если
  переданы), `objects_delete` (по `resource`), `context_append` (дописать
  блок). `source_fingerprint` при этом не меняется — `map_update` фиксирует
  опыт использования, а не переосвежает знание о параметрах подключения.

Сценарий 1С формулирует это агенту прямым текстом (`manifest.yaml`,
сценарий «Подключить 1С и изучить структуру данных», шаг «Сохранить карту»):

```yaml
- { title: "Сохранить карту", detail: "Самопроверка: выполнить запросы из examples для 3–5 главных объектов, расхождения исправить. Затем map_save: context — общие сведения и грабли, objects — resource/category/purpose/fields/notes/examples." }
```

Платформа сама подсказывает агенту, когда карту стоит подгрузить/обновить:
hint-текст приклеивается к **первому тулу бандла** (`provider.mapHintText`) —
«есть карта знаний — вызови `map_load` перед разведкой», а если она устарела
(параметры подключения поменялись после сохранения — `Stale`) — «проверь
актуальность и обнови `map_save`». Немедленную фиксацию опыта требует само
описание тула `map_update` (`platform_tools.yaml`): «Вызывай сразу, как
только преодолел ошибку взаимодействия и нашёл рабочий способ, или когда
данные разошлись с картой — не жди конца задачи»; сценарий 1С в шаге
«Исследование» просит то же для самой первичной разведки — фиксировать в
карту (через последующий `map_save`) только реально вернувшиеся поля и
1–2 `examples` из выполнившихся вызовов на объект.

---

## 2. Сценарии в манифесте

`scenarios:` — авторский комплект готовых плейбуков навыка: платформа
показывает их на вкладке «Сценарии» и позволяет запустить в один клик.
Формат — двухслойный, как у карты знаний: `name`/`description` и заголовки
шагов (`steps[].title`) видит **пользователь** (чек-лист хода выполнения);
`tech_context` и `steps[].detail` видит только **агент** — это инструкция,
не UI-текст.

Полный пример — сценарий 1С (`manifest.yaml`, версия 1.5.0):

```yaml
scenarios:
  - name: "Подключить 1С и изучить структуру данных"
    description: "Настроить подключение, проверить его и построить карту знаний базы"
    tech_context: >-
      Первичное подключение 1С: настройка → проверка → исследование → карта.
      Все факты — из реальных ответов 1С, ничего не выдумывать. Адрес
      публикации — БЕЗ хвоста после имени базы (частая ошибка — /ru_RU в
      конце). При любом диагнозе не-ok у check_connection появляется кнопка
      формы настроек — предлагай пользователю править через неё, секреты в
      чат не вводить.
    steps:
      - { title: "Проверить настройку", detail: "Вызвать discover или check_connection; код not_configured — объяснить поля группы «Подключение к 1С» (адрес публикации без хвоста, логин/пароль пользователя интеграции) и попросить заполнить открывшуюся форму, дождаться подтверждения пользователя." }
      - { title: "Проверить подключение", detail: "check_connection: bad_url — показать диагноз и suggested_base_url как готовое исправление, попросить поправить адрес в форме и повторить; bad_auth — неверный логин/пароль; no_role — нужна роль «Удалённый доступ OData» на стороне 1С." }
      - { title: "Обзор объектов", detail: "discover: список объектов состава OData. Согласовать с пользователем ключевые области учёта (номенклатура, контрагенты, документы продаж и т.п.) — не исследовать все объекты подряд." }
      - { title: "Исследование", detail: "Для каждого ключевого объекта — проверочное чтение read с явным $select полей, которые пойдут в карту, и $top=3. В карту — только реально вернувшиеся поля; каждому объекту 1–2 examples из выполнившихся вызовов." }
      - { title: "Сохранить карту", detail: "…" }
      - { title: "Резюме", detail: "Кратко: что подключено, какие области покрыты картой, 3–4 примера задач, которые теперь можно поручать (остатки, продажи, карточки контрагентов, проведение документов)." }
```

Лимиты манифеста (`sdk/manifest/validate.go`): до 50 сценариев на бандл,
имена уникальны в пределах бандла, `name` ≤128 рун, `description` ≤1024 рун,
`tech_context` ≤16384 байт, до 20 шагов, `title` шага ≤200 рун, `detail`
шага ≤4096 байт — см. также раздел `Scenario` в `manifest.md`.

**Посев при публикации версии.** Авторский комплект сценариев сеет платформа
сама — код не нужен. `parseAuthorScenarios` + `authorScenarioSeeder`
(`services/skillfactory/seed_scenarios.go`) вызывают
`scenarios.Service.SeedAuthor(bundle, version, inputs)` в двух точках: при
подаче embedded-бандла и при апруве версии на маркетплейсе — оба пути к
этому моменту уже прошли валидацию манифеста mcphub. Манифест **без**
`scenarios:` тоже сеется (пустым набором) — так снятие сценариев в новой
версии бандла вычищает старый комплект, а не оставляет висеть сироту.

---

## 3. Тул проверки подключения

`check_connection` — конвенция, не обязательное поле схемы: отдельный тул
без аргументов, который делает один диагностический запрос и возвращает
структурный вердикт вместо голого HTTP-статуса. Манифест 1С:

```yaml
- id: check_connection
  description: "Проверить подключение к 1С и диагностировать проблему: status ok|bad_url|bad_auth|no_role|unreachable + пояснение; при подозрении на лишний хвост адреса — suggested_base_url с исправленным вариантом. Вызывай после настройки подключения, при первой ошибке связи или onec_not_found и в сценарии подключения. При не-ok объясни пользователю диагноз своими словами и предложи поправить настройку в открывшейся форме (кнопка появляется автоматически); suggested_base_url предложи как готовое исправление."
  input_schema:
    type: object
    properties: {}
  capabilities_required:
    - { name: settings }
    - { name: log }
    - { name: open_secrets_ui }
    - name: http
      config: { hosts_from_params: [conn.base_url] }
```

Структурный результат (`mapping.go`):

```go
// checkVerdict — структурный диагноз check_connection (result-JSON конверта).
type checkVerdict struct {
	Status           string `json:"status"` // ok | bad_url | bad_auth | no_role | unreachable
	Detail           string `json:"detail"`
	SuggestedBaseURL string `json:"suggested_base_url,omitempty"`
	EntityCount      int    `json:"entity_count,omitempty"`
	Warning          string `json:"warning,omitempty"`
}
```

Классификация HTTP-ответа сервиса в статус и **текст, что чинить и где**
(`classifyCheck`):

```go
func classifyCheck(status int, body, baseURL string) checkVerdict {
	suggested, _ := suspectTail(baseURL)
	switch {
	case status == 401:
		return checkVerdict{Status: "bad_auth",
			Detail: "1С отклонила логин/пароль пользователя интеграции — проверь учётные данные в настройках подключения"}
	case status == 403:
		return checkVerdict{Status: "no_role",
			Detail: "пользователь 1С есть, но у него нет роли «Удалённый доступ OData» — выдайте роль на стороне 1С"}
	case status == 404:
		return checkVerdict{Status: "bad_url", SuggestedBaseURL: suggested,
			Detail: "публикация по адресу не найдена — проверь «Адрес публикации»; частая ошибка — лишний хвост вроде /ru_RU после имени базы"}
	case status < 200 || status >= 300:
		return checkVerdict{Status: "unreachable", Detail: "1С вернула статус " + strconv.Itoa(status)}
	}
	var doc struct {
		Value []json.RawMessage `json:"value"`
	}
	if json.Unmarshal([]byte(body), &doc) != nil || doc.Value == nil {
		return checkVerdict{Status: "bad_url", SuggestedBaseURL: suggested,
			Detail: "по адресу отвечает не OData-сервис — похоже, указан адрес страницы, а не публикации базы"}
	}
	return checkVerdict{Status: "ok", Detail: "подключение работает",
		EntityCount: len(doc.Value), Warning: discoverWarning(baseURL, body)}
}
```

Сетевая ошибка (транспорт/VPN) классифицируется отдельно в `checkConnection()`
как `unreachable` до вызова `classifyCheck` (запрос вообще не дошёл до 1С).

**`suggested_base_url` — предложение, не автоперебор.** `suspectTail`
эвристиками без единого сетевого запроса ищет типичный лишний хвост адреса
(сегмент-локаль `ru_RU`/`en_US`, уже включённый `/odata`, страницу
`.html`/`.htm`/`login`) и возвращает адрес без хвоста как **вариант,
который предлагается пользователю** — платформа никогда не перебирает
варианты пути по сети сама (осознанное решение брейншторма, см.
`docs/superpowers/specs/2026-07-25-skills-setup-ux-and-experience-design.md`
§2.2).

**`open_secrets_ui` при не-ok — self-only.** Как только статус не `ok`,
`checkConnection()` сам просит платформу открыть форму секретов **своего же**
бандла:

```go
if v.Status == "ok" {
	logf("info", "ok, объектов "+strconv.Itoa(v.EntityCount))
} else {
	logf("warn", v.Status+": "+v.Detail)
	if _, err := OpenSecretsUI(bundleSelf); err != nil { // bundleSelf = "1c-connector"
		logf("debug", "open_secrets_ui: "+err.Error())
	}
}
```

Платформа решает это на границе capability, не доверяя аргументу тула:
адресата формы `capbackend.handleOpenSecretsUI` берёт из **подписанного**
`cl.Bundle` вызывающего навыка. Аргумент `bundle` обязателен по формату
вызова, но у обычного бандла адресата не выбирает и причиной отказа не
служит; чужую форму открывает только `skill-god`:

```go
func secretsFormTarget(cl Claims, named string) string {
	if isSkillGod(cl) {
		return bundleID(named)
	}
	return bundleID(cl.Bundle)
}
```

Поэтому `bundleSelf` может быть коротким именем из манифеста. Платформа
исполняет навык под другим именем — с префиксом владельца после загрузки
(`p.<профиль>.<имя>`, `t.<орг>.<имя>`), под именем копии, после передачи в
организацию или под именем листинга каталога, — и во всех этих случаях
открывает форму того бандла, под которым навык исполняется.

Capability целиком гасится флагом `SKILL_GOD_SECRETS_UI_ENABLED=false` →
`capability_not_configured` для любого бандла (не только skill-god).

---

## 4. Код «не настроено»

`Settings(group)` (см. `capabilities.md`) возвращает бизнес-ошибку
`settings_not_configured`, когда ни один экземпляр группы ещё не заполнен.
Это штатная ветка, а не сбой — падать здесь нельзя. `loadConn()` 1С ловит её
и превращает в собственный код `not_configured` с точным человеческим
объяснением, какую группу заполнить:

```go
func loadConn() (onecConn, int64, bool) {
	res, err := Settings("conn")
	if err != nil {
		var e *EnvError
		if errors.As(err, &e) && e.Code == "settings_not_configured" {
			return onecConn{}, failEnvelope("not_configured",
				"подключение к 1С не настроено: заполните группу «Подключение к 1С» в настройках навыка"), false
		}
		return onecConn{}, failEnvelope("settings_backend_error",
			"не удалось прочитать настройки подключения, попробуйте позже"), false
	}
	conn, ok := buildConn(res.Params, res.Secrets)
	if !ok {
		return onecConn{}, failEnvelope("not_configured", "подключение к 1С заполнено не полностью"), false
	}
	…
}
```

Почему это важно с 2026-07-25 (спека `2026-07-25-skills-setup-ux-and-experience-design.md`):
незаполненная `required`-группа настроек **больше не блокирует** ни установку,
ни включение, ни листинг навыка в меню — навык остаётся вызываемым, просто
без настроенного подключения (`activation/service.go`: «незаполненная
required-группа с 2026-07-25 не блокирует ни SetMode, ни установку»; меню `/`
в чате больше не прячет такие навыки, а помечает `needsSetup`, см.
`web/src/lib/utils/skills.ts`). Значит **любой** тул коннектора должен быть
готов получить `settings_not_configured` в любой момент и обработать это как
обычную бизнес-ветку: понятно объяснить пользователю, каких именно полей не
хватает (не «ошибка 409», а «укажите адрес публикации и пароль»), и не
уронить выполнение.

Открыть форму настроек программно (`open_secrets_ui`) может только тот тул,
который явно объявил эту capability — в 1С это `check_connection`. Он делает
это на ОБЕИХ ветках отказа `loadConn()`: пока подключение не заполнено вообще
(код `not_configured` — самый частый первый путь на свежеустановленном
навыке, т.к. установка/включение больше не требуют настройки, см. выше)
`checkConnection()` вызывает `OpenSecretsUI(bundleSelf)` сразу, до
HTTP-запроса; если же подключение заполнено (`buildConn` вернул `ok=true`),
но диагностика после HTTP-запроса даёт не-`ok` статус
(`bad_url`/`bad_auth`/`no_role`/`unreachable`) — тоже вызывает (раздел 3
выше). Оба вызова best-effort: ошибка `OpenSecretsUI` (например, capability
выключена флагом `SKILL_GOD_SECRETS_UI_ENABLED`, или открывать некуда — нет
агент-сессии) уходит в debug-лог и не валит тул — конверт `check_connection`
в любом случае содержит структурный диагноз.

Остальные тулы коннектора (`discover`/`read`/`create`/`update`/`delete`/
`post_document`) саму форму НЕ открывают: их `loadConn()` тоже может вернуть
`not_configured`, но эти тулы не объявили capability `open_secrets_ui` и не
вызывают `OpenSecretsUI`. Для этого пути (пользователь работает через тул,
отличный от `check_connection`, а подключение ещё не заполнено) конвенция
полагается на текст инструкции авторского сценария (шаг «Проверить
настройку»): объяснить пользователю нужные поля («адрес публикации без
хвоста, логин/пароль пользователя интеграции») и попросить их заполнить через
настройки навыка (или вызвать `check_connection`, который откроет форму сам),
дождавшись подтверждения, прежде чем повторять попытку.
