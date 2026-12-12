# pob2_engine · v2.x.x

**Единственные источники игровых данных для расчётов второй версии — официальные публикации Grinding Gear Games и сам клиент Path of Exile 2.** Дерево и базовые характеристики классов взяты из [выгрузки GGG 1.0.0](https://github.com/grindinggear/poe2-skilltree-export/releases/tag/1.0.0). Значения из клиента игрок пока переносит в план вручную. Автоматического чтения игровых файлов нет.

Собственный движок на Go рассчитывает планы JSON локально. Он не загружает PoB, не обращается к сторонним базам и не переключается на Lua при неподдержанных свойствах. Условные цифры в учебном примере нужны для проверки арифметики.

```sh
go build -o pob2-engine ./cmd/pob2-engine
./pob2-engine calculate --file testdata/native/warrior.json
```

[Расчёты и ограничения](docs/NATIVE.md) · [Интерфейс v2.x.x](https://github.com/Hecatoncheir/pob2_ui/tree/v2.x.x)

## Прежний режим с PoB

Следующие инструкции относятся к XML, сессиям и прежним выпускам. В опубликованной версии v0.0.25 расчёта планов v2 ещё нет.

Движок для сборок Path of Exile 2. Сервис на Go хранит общие сессии, применяет правки и передаёт расчёты оригинальному Lua на LuaJIT. Доступны CLI, MCP и gRPC. [PoB II](https://github.com/Hecatoncheir/pob2_ui) использует движок в настольном интерфейсе.

Закреплённая исходная версия — [Path of Building PoE2 v0.24.0](https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2/releases/tag/v0.24.0). При первой загрузке данных нужен интернет. После установки PoB расчёты доступны офлайн.

## Установка и быстрый старт

Скачайте файл для Windows x64, Linux x64 или macOS arm64 и сверьте его с `SHA256SUMS`. Переименуйте файл в `pob2-engine` (`pob2-engine.exe` на Windows). На Linux и macOS выполните `chmod +x pob2-engine`. [Последний стабильный выпуск](https://github.com/Hecatoncheir/pob2_engine/releases/latest) · [Установка и обновление](docs/RELEASE.md)

```sh
./pob2-engine --version
./pob2-engine pob-data ensure
./pob2-engine calculate --file build.xml
```

На Windows используйте `.\pob2-engine.exe`. Для общей сохраняемой сессии и экспорта XML следуйте [примерам CLI](docs/CLI-BUILDS.md). Команды `doctor` и `update --check` показывают состояние компонентов и доступные обновления.

В PoB II параметры MCP можно скопировать из окна «Правки через pob2mcp». Через это подключение доступны команды движка и разрешённые действия в окне приложения. [Руководство MCP](https://github.com/Hecatoncheir/pob2_ui/blob/main/docs/MCP-EDITOR.md)

## Разработка

Версия Go закреплена в [go.mod](go.mod). Из корня репозитория выполните:

```sh
go build ./cmd/pob2-engine
go vet ./...
go test ./...
```

Для тестов с настоящим Lua укажите `POB2_ENGINE_POB_DIR` и `POB2_ENGINE_POB_NATIVE_DIR` из ответа `pob-data ensure`. [Источники эталонов и воспроизведение](testdata/reference/README.md)

## Документация

- [Сессии и gRPC API](docs/SESSION-API.md) · [События](docs/SESSION-EVENTS.md) · [Хранение и восстановление](docs/SESSION-STORAGE.md)
- [Изменения сборки](docs/BUILD-COMMANDS.md) · [Каталог PoB](docs/CATALOG.md) · [Жизненный цикл сервера](docs/SERVER-LIFECYCLE.md)
- [Выпуски и проверки](docs/RELEASE.md#условия-публикации) · [История изменений](CHANGELOG.md) · [План разработки](TODO.md)
- [Лицензия MIT](LICENSE) · [Сторонние лицензии и источники](THIRD_PARTY_NOTICES.md)
