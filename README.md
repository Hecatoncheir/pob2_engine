# pob2_engine

**Автономный режим.** Команда `native` рассчитывает отдельный план JSON на Go без установки PoB и подключения к сети. Источники данных — официальное дерево GGG и параметры пользователя. См. [модель, примеры и ограничения](docs/NATIVE.md). Для проверки нужен бинарник из текущих исходников. В опубликованной версии v0.0.25 этой команды нет.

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
