# PoB2Engine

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

Команда `coverage` проверяет разбор свойств дерева. Для конкретной сборки смотрите предупреждения в отчёте. Часть механик ещё не участвует в расчёте, а показатели урона и защиты требуют сверки с игрой.

Дерево GGG встроено. Для каталога камней и предметов положите [client-data.json](https://github.com/Hecatoncheir/pob2_data/tree/main/data/ui) рядом с движком или задайте путь к файлу через `POB2_GAME_DATA`. Доступ к сети и установленной игре во время расчёта не нужен.

## Интеграция

Для локального сервера MCP используйте `./pob2-engine workbench` по стандартным потокам ввода и вывода. Для работы с открытым окном см. [подключение к редактору](https://github.com/Hecatoncheir/pob2_ui/blob/main/docs/MCP-EDITOR.md).

[Формулы](docs/RULES.md) · [Расчёты](docs/NATIVE.md) · [Проверка камней](docs/GEMS.md) · [Смена лиги](docs/LEAGUES.md) · [Сверка с PoB](tool/reference/README.md)
