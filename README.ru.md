# KeePassXC Proxy для Go

[English](README.md) | Русский

CLI и Go-библиотека для чтения секретов из открытой и разблокированной базы KeePassXC через штатный процесс `keepassxc-proxy`. Команда `get` читает поле записи по пути в базе, а `run` находит запись по URL и передаёт выбранные поля в окружение запускаемой программы.

## Сборка

Для сборки нужен Go 1.25.0 или новее. Запустите из корня репозитория:

| Платформа | Команда | Результат |
| --- | --- | --- |
| Linux | `sh ./build.sh` | `dist/keepassxc-proxy-go` |
| Windows (PowerShell) | `.\build.bat` | `dist/keepassxc-proxy-go.exe` |

Скрипты создают каталог `dist`, явно задают целевую ОС и собирают CLI без CGO. Для другой архитектуры задайте `GOARCH` перед сборкой. Повторная сборка для той же ОС записывает результат по тому же пути.

## Быстрый старт

1. Установите KeePassXC со штатным `keepassxc-proxy` и включите **Настройки → Интеграция с браузерами**. Для CLI достаточно самого KeePassXC и прокси. [Руководство KeePassXC](https://keepassxc.org/docs/KeePassXC_UserGuide#_browser_integration)
2. Запустите KeePassXC, откройте и разблокируйте базу. Для примеров создайте тестовую запись `Demo/Example` с паролем и URL `https://service.example`.
3. Выполните `associate`, задайте имя подключения в диалоге KeePassXC, подтвердите его и сохраните базу.
4. Вызовите `get`. Если KeePassXC запросит доступ к записи, подтвердите его. Команды ниже отбрасывают значение и показывают только код завершения. Код `0` означает, что CLI получил поле.

**Linux**

```sh
./dist/keepassxc-proxy-go associate
./dist/keepassxc-proxy-go get 'Demo/Example' >/dev/null
echo "$?"
```

**Windows (PowerShell)**

```powershell
.\dist\keepassxc-proxy-go.exe associate
.\dist\keepassxc-proxy-go.exe get 'Demo/Example' > $null
$LASTEXITCODE
```

CLI ищет `keepassxc-proxy` в `PATH`. На Windows он также проверяет `%ProgramFiles%\KeePassXC\keepassxc-proxy.exe`. Для другого расположения укажите `-proxy`. Файл `association.json` содержит данные регистрации. Храните его в закрытом пользовательском каталоге.

## Документация

- [Команды и примеры для Windows и Linux, файл регистрации, ограничения и диагностика](docs/usage.ru.md)
- [Пример чтения из Go](examples/read-secret/main.go)
- [Протокол интеграции KeePassXC](https://github.com/keepassxreboot/keepassxc-browser/blob/develop/keepassxc-protocol.md)

## Проверка

`go test ./...` запускает тесты с подставным прокси. Для проверки с запущенным KeePassXC используйте пример выше или выполните в `cmd.exe` команду `test.bat "Demo/Example"`.
