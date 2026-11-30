# KeePassXC Proxy for Go v0.1.0

[English](#english) | [Русский](#русский)

## English

Initial release of the KeePassXC CLI and Go library. Read secrets from an open, unlocked KeePassXC database through `keepassxc-proxy`.

### Features

- `associate` registers the CLI with KeePassXC and saves the connection credentials to a local association file.
- `get` reads a password, username, or `KPH:` custom field by entry path.
- `run` looks up an entry by URL and passes selected fields to a child process as environment variables. Use `-uuid` to select an entry when several match.
- The Go library includes a runnable example that confirms a field was read without displaying the secret.

### Build and setup

- Build from source with Go 1.25.0 or later. Run `sh ./build.sh` on Linux or `.\build.bat` in PowerShell on Windows. Both scripts place the binary in `dist`.
- To build the release archives, run `go run ./cmd/package-release v0.1.0`. The command writes Linux `.tar.gz` and Windows `.zip` archives for `amd64` and `arm64` to `dist/v0.1.0`.
- Enable Browser Integration in KeePassXC and unlock the database before running the CLI. Confirm the association in KeePassXC and save the database.
- In KeePassXC 2.8.0, `get` may crash KeePassXC when reading an entry with no URL after access is approved. For entries without a website, set `https://keepassxc.invalid/` as the entry URL.

[Quick start](https://github.com/ldapomni/keepassxc-proxy-go/blob/main/README.md#quick-start) · [Usage guide](https://github.com/ldapomni/keepassxc-proxy-go/blob/main/docs/usage.md)

## Русский

Первый выпуск CLI и Go-библиотеки для KeePassXC. Инструмент читает секреты из открытой и разблокированной базы KeePassXC через `keepassxc-proxy`.

### Возможности

- `associate` регистрирует CLI в KeePassXC и сохраняет данные подключения в локальном файле регистрации.
- `get` читает пароль, имя пользователя или дополнительное поле `KPH:` по пути записи.
- `run` ищет запись по URL и передаёт выбранные поля в окружение дочернего процесса. Если найдено несколько записей, нужную можно выбрать через `-uuid`.
- В комплекте с Go-библиотекой есть пример, который подтверждает чтение поля без вывода секрета.

### Сборка и настройка

- Для сборки из исходников нужен Go 1.25.0 или новее. Запустите `sh ./build.sh` на Linux или `.\build.bat` в PowerShell на Windows. Оба скрипта сохраняют программу в `dist`.
- Чтобы собрать архивы релиза, выполните `go run ./cmd/package-release v0.1.0`. В каталоге `dist/v0.1.0` появятся архивы `.tar.gz` для Linux и `.zip` для Windows для архитектур `amd64` и `arm64`.
- Включите интеграцию с браузерами в KeePassXC и разблокируйте базу перед запуском CLI. Подтвердите регистрацию в KeePassXC и сохраните базу.
- В KeePassXC 2.8.0 вызов `get` для записи без URL может привести к аварийному завершению KeePassXC после подтверждения доступа. Для записей без сайта укажите `https://keepassxc.invalid/` в поле URL.

[Быстрый старт](https://github.com/ldapomni/keepassxc-proxy-go/blob/main/README.ru.md#быстрый-старт) · [Руководство](https://github.com/ldapomni/keepassxc-proxy-go/blob/main/docs/usage.ru.md)
