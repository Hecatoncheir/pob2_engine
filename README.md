# PoB2Engine

[Подбор экипировки по бюджету](docs/SESSION-API.md#сравнение-предложений-рынка) доступен через MCP и gRPC. Поиск по предложениям работает с переданными текстами предметов и ценами. [Оценки уникальных предметов](docs/SESSION-API.md#цены-уникальных-предметов) доступны через `pob_trade_prices` отдельно от расчётов персонажа.

Локальный движок на Go для [мастерской PoB II](https://github.com/Hecatoncheir/pob2_ui). Рассчитывает ресурсы, защиту и урон персонажа Path of Exile 2 с учётом дерева, экипировки, камней и последовательности действий. CLI, MCP и gRPC используют одни и те же формулы.

[Скачать движок](https://github.com/Hecatoncheir/pob2_engine/releases/latest) · [История версий](CHANGELOG.md) · [План разработки](TODO.md)

## Первый расчёт

В корне репозитория с Go 1.27.4 выполните

```sh
go build -o pob2-engine ./cmd/pob2-engine
./pob2-engine doctor
./pob2-engine native --file testdata/native/warrior.json
./pob2-engine coverage
```

Команда `coverage` проверяет разбор свойств дерева. В [каталоге MCP](docs/GEMS.md) клиента 27491293 остаются ограничения у 208 умений и 19 поддержек с учётом качества. Из выбора исключены 146 служебных записей и [51 недоступный камень](docs/GEMS.md#версия-7181-редакция-106). В 150 из 549 архивных сценариев встречается `unsupported`. Для конкретной сборки проверяйте условия и предупреждения в отчёте. Урон и защита требуют сверки с игрой.

[Проверка сценарных эффектов дерева](docs/NATIVE.md#сценарные-эффекты-дерева) охватывает 277 вариантов. Для каждого есть расчёт с узлом и контроль без него. Ожидаемые величины заданы по свойствам клиента и условиям модели. Для проверки хода боя нужны отдельные измерения в игре.

Дерево GGG встроено. Для каталога камней и предметов положите [client-data.json](https://github.com/Hecatoncheir/pob2_data/tree/main/data/ui) рядом с движком или задайте путь к файлу через `POB2_GAME_DATA`. Доступ к сети и установленной игре во время расчёта не нужен.

## Как обновить данные лиги

Инструкция для разработчика. `pob2-data` готовит файлы из копии клиента и экспорта GGG. `pob2-engine` встраивает дерево и формулы при сборке, а каталог предметов и камней читает из `POB2_GAME_DATA`. Игроку достаточно обновить приложение.

### Вышла новая лига

| Когда | Что сделать | Как и зачем |
|---|---|---|
| 1. До замены данных | Сохранить старые расчёты | `league snapshot` сохранит каталог и контрольную сборку. `pob2-data index` подготовит старые данные для сравнения по ID. |
| 2. Когда вышли клиент и [дерево GGG](https://github.com/grindinggear/poe2-skilltree-export) | Собрать новый комплект | `scan` → проверить таблицы и обновить `sources.json` → `prepare --tree … --previous …` → `manifest` → `verify` → `index` → `compare`. Разобрать изменения узлов, камней, предметов и правил. |
| 3. После сравнения | Обновить движок и интерфейс | Перенести проверенные файлы, адаптировать формулы, выполнить тесты, `go build` и `coverage`. |
| 4. До выпуска | Проверить перенос сборок | `league compare` покажет конфликты, изменения показателей и этапов прокачки. Проверить копии сборок и запуск без сети. |

### Вышел патч текущей лиги

| Когда | Что сделать | Как и зачем |
|---|---|---|
| 1. До замены данных | Сохранить точку сравнения | Повторить `league snapshot` и `index` в новой папке патча. |
| 2. После обновления клиента | Определить, что изменилось | Сверить описание патча, дерево GGG и результат `scan`. При изменениях повторить шаг 2 ниже. Если дерево прежнее, вызвать `prepare` без `--tree` и `--previous`. |
| 3. Когда известны отличия | Обновить затронутые части | При изменении механик проверить формулы и пересобрать движок. Если изменились только изображения, обновить ресурсы и проверить интерфейс. |
| 4. Перед выпуском исправления | Проверить результат | Повторить `league compare` на тех же сборках. Если игровые данные, правила и ресурсы не изменились, отдельный выпуск не нужен. |

<details>
<summary><strong>Команды для шагов 1–4 и проверка результата</strong></summary>

**1. Снимите исходные данные.** Начните в корне `pob2_engine`. Рядом нужен [pob2_data](https://github.com/Hecatoncheir/pob2_data). Команды рассчитаны на один сеанс оболочки. Замените учебный XML на свою сборку. Сохраните путь `$run`. Снимок с XML содержит и личные заметки.

```sh
engine="$PWD"
data="$engine/../pob2_data"
run="$(mktemp -d "$HOME/pob2-check.XXXXXXXX")"
echo "$run"
export POB2_GAME_DATA="$data/data/ui/client-data.json"
go build -o "$run/old" ./cmd/pob2-engine
"$run/old" league version
"$run/old" league snapshot --out "$run/before.json"
"$run/old" league snapshot --file testdata/native/sessions/fireball.xml --out "$run/build-before.json"
cd "$data"
go build -o "$run/pob2-data" ./cmd/pob2-data
"$run/pob2-data" verify
"$run/pob2-data" index --out "$run/before"
```

**2. Сравните каталоги.** Подготовьте [окружение и отдельную копию Bundles2](https://github.com/Hecatoncheir/pob2_data/blob/main/docs/UPDATE.md). Код выхода 4 у `scan` означает расхождение хешей. Проверьте отличия и только потом обновите в `sources.json` номер клиента, лигу, версии деревьев и хеши. При расхождении структуры таблиц сначала исправьте их чтение. Результат `prepare` храните вне каталога игры.

```sh
bundles="/путь/к/копии/Bundles2"
"$run/pob2-data" scan --bundles "$bundles"
```

После проверки источников выполните **один** вариант `prepare`. Для нового дерева укажите ZIP нового экспорта и `data.json` прежнего дерева.

```sh
"$run/pob2-data" prepare --bundles "$bundles" --out "$run/data" \
  --tree /путь/к/новому/ggg-tree.zip --previous /путь/к/прежнему/data.json
```

Если дерево прежнее, используйте архив из `pob2_data`.

```sh
"$run/pob2-data" prepare --bundles "$bundles" --out "$run/data"
```

Сохраните манифест кандидата отдельно. `verify` сверяет файлы с манифестом, а `compare` показывает содержательные изменения.

```sh
"$run/pob2-data" manifest --data "$run/data" > "$run/release.json"
"$run/pob2-data" verify --data "$run/data" --lock "$run/release.json"
git diff --no-index release.json "$run/release.json"  # код 1 означает наличие отличий
"$run/pob2-data" index --data "$run/data" --out "$run/after"
"$run/pob2-data" compare --from "$run/before" --to "$run/after"
"$run/pob2-data" compare --from "$run/before" --to "$run/after" --section gems --details
```

**3. Пересоберите и проверьте.** После проверки перенесите содержимое `$run/data/engine/` в `pob2_engine/internal/domain/`, ресурсы из `$run/data/ui/` в `pob2_ui/assets/ggg/`. Обновите [привязки версий, хеши и формулы](docs/LEAGUES.md#подготовка-следующего-выпуска). Для таблиц клиента, которые движок читает отдельно, проверьте генераторы [встроенных данных](docs/NATIVE.md#режимы-боя-и-оценка-порогов). При изменении формул Go увеличьте `formulaVersion`. В проекте данных [обновите манифест и каталог](https://github.com/Hecatoncheir/pob2_data/blob/main/docs/UPDATE.md#6-принять-результат).

```sh
cd "$engine"
export POB2_GAME_DATA="$run/data/ui/client-data.json"
python3 tool/check_tree.py
go vet ./...
go test ./...
go test -race ./...
go build -o "$run/new" ./cmd/pob2-engine
"$run/new" league version
"$run/new" coverage
```

**4. Проверьте сборку.** Первая команда показывает изменения каталога, вторая пересчитывает сохранённый XML и проверяет его план прокачки. Обе оставляют исходную сборку без изменений.

```sh
"$run/new" league compare --from "$run/before.json" --summary
"$run/new" league compare --from "$run/build-before.json"
```

Сопоставьте `before` и `after`, проверьте `conflicts` и `warnings`. При наличии `preview` можно **сохранить отдельную копию**. Подставьте значение `preview` вместо `ХЕШ`. При конфликте сначала исправьте сборку и повторите проверку.

```sh
"$run/new" league compare --from "$run/build-before.json" --expect ХЕШ --out "$run/build-new.xml"
```

</details>

## Интеграция

Для локального сервера MCP используйте `./pob2-engine workbench` по стандартным потокам ввода и вывода. Для работы с открытым окном см. [подключение к редактору](https://github.com/Hecatoncheir/pob2_ui/blob/main/docs/MCP-EDITOR.md).

[Формулы](docs/RULES.md) · [Расчёты](docs/NATIVE.md) · [Проверка камней](docs/GEMS.md) · [Смена лиги](docs/LEAGUES.md) · [Сверка с PoB](tool/reference/README.md)
