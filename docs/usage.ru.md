# Использование KeePassXC Proxy для Go

[English](usage.md) | Русский

Сначала [соберите CLI и зарегистрируйте подключение](../README.ru.md#быстрый-старт). В примерах используется тестовая запись `Demo/Example` с URL `https://service.example`. Заполните у неё имя пользователя и пароль.

## Команды и параметры

```text
keepassxc-proxy-go associate [-proxy path] [-config file] [-timeout duration]
keepassxc-proxy-go get [-field name] [-proxy path] [-config file] [-timeout duration] entry-path
keepassxc-proxy-go run -url URL [-uuid UUID] [-env NAME=field]... [-proxy path] [-config file] [-timeout duration] -- command [args...]
```

| Параметр | Назначение |
| --- | --- |
| `-proxy path` | Полный путь к штатному `keepassxc-proxy`. |
| `-config file` | Путь к файлу регистрации. Используйте один и тот же путь в `associate` и последующих командах. |
| `-timeout duration` | Время на запросы и диалоги KeePassXC. По умолчанию `90s`. Допустимы, например, `30s` и `2m`. |
| `get -field name` | Поле записи. По умолчанию `password`. Доступны `username` и дополнительные поля с префиксом `KPH: `. |
| `run -url URL` | URL для поиска по правилам KeePassXC. Используйте HTTP или HTTPS без учётных данных в URL. |
| `run -uuid UUID` | Идентификатор из свойств записи. Укажите его, если по URL доступны несколько записей. |
| `run -env NAME=field` | Переменная окружения дочерней команды и поле записи. Флаг можно повторять. Если его опустить, используется `KEEPASSXC_PASSWORD=password`. |

Ставьте параметры `get` перед путём к записи. В `run` после `--` указывайте исполняемый файл и его аргументы. При успехе CLI возвращает код `0`. Команда `run` передаёт код завершения дочерней программы.

## Чтение поля по пути

Разделяйте имена групп и заголовок записи символом `/`. Опускайте имя корневой группы. Для записи непосредственно в корне укажите только её заголовок. `get` ожидает одну доступную запись и пишет значение в стандартный вывод без добавленного перевода строки.

**Linux**

```sh
password=$(./dist/keepassxc-proxy-go get 'Demo/Example')
./dist/keepassxc-proxy-go get -field username 'Demo/Example'
./dist/keepassxc-proxy-go get -field 'KPH: API token' 'Demo/Example'
```

**Windows (PowerShell)**

```powershell
$password = .\dist\keepassxc-proxy-go.exe get 'Demo/Example'
.\dist\keepassxc-proxy-go.exe get -field username 'Demo/Example'
.\dist\keepassxc-proxy-go.exe get -field 'KPH: API token' 'Demo/Example'
```

Две последние команды печатают значение. Чтобы получить `KPH: API token`, создайте дополнительный атрибут с этим именем и включите возврат дополнительных строковых полей в настройках интеграции KeePassXC. [Руководство по дополнительным полям](https://keepassxc.org/docs/KeePassXC_UserGuide#_additional_fill_in_fields)

## Запуск программы с секретами

Эти примеры проверяют, что обе переменные заполнены. Значения остаются в окружении проверочной команды.

**Linux**

```sh
./dist/keepassxc-proxy-go run -url https://service.example \
  -env APP_USER=username -env APP_PASSWORD=password -- \
  sh -c 'test -n "$APP_USER" && test -n "$APP_PASSWORD"'
```

**Windows (PowerShell)**

```powershell
.\dist\keepassxc-proxy-go.exe run -url https://service.example `
  -env APP_USER=username -env APP_PASSWORD=password -- `
  powershell.exe -NoProfile -Command 'if ($env:APP_USER -and $env:APP_PASSWORD) { exit 0 } else { exit 1 }'
```

Замените проверочную команду после `--` на своё приложение. Для передачи дополнительного атрибута добавьте `-env "APP_TOKEN=KPH: API token"`. Дочерняя программа и процессы, которым она передаст своё окружение, могут читать полученные секреты.

## Файл регистрации

| Платформа | Путь по умолчанию |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/keepassxc-proxy-go/association.json` или `$HOME/.config/keepassxc-proxy-go/association.json`, если `XDG_CONFIG_HOME` не задан. |
| Windows | `%APPDATA%\keepassxc-proxy-go\association.json`. |

Для разных баз можно использовать отдельные файлы `-config`. Храните их в закрытом пользовательском каталоге на файловой системе с поддержкой жёстких ссылок. При новой регистрации выберите свободный путь. `associate` оставляет существующий файл на месте. Храните базы KeePassXC и файлы регистрации вне Git, в том числе файлы `-config` с произвольными именами.

## Ограничения и диагностика

- Во время запроса KeePassXC должен быть запущен, база открыта и разблокирована, а интеграция с браузерами включена. KeePassXC управляет разрешениями и может запросить подтверждение доступа.
- В KeePassXC 2.8.0 чтение записи без URL через `get` может привести к аварийному завершению KeePassXC после подтверждения доступа. Если у записи есть сайт, используйте его адрес. Для записи без сайта укажите `https://keepassxc.invalid/` в поле **URL** или в разделе **Интеграция с браузерами → Дополнительные URL**, затем сохраните базу. [Сортировка записей в KeePassXC 2.8.0](https://github.com/keepassxreboot/keepassxc/blob/2.8.0/src/browser/BrowserService.cpp#L1175-L1239)
- В пути для `get` зарезервирована последовательность `by-path/`. При нескольких совпадениях уточните путь или обеспечьте уникальность записи. Для поиска по URL у `run` есть параметр `-uuid`.
- При `context deadline exceeded` проверьте, ждёт ли KeePassXC подтверждения. Для следующей попытки можно увеличить `-timeout`.
- При ошибке запуска прокси передайте `-proxy` с полным путём к нему. Если регистрация отклонена, проверьте, что открыта нужная база и CLI читает её файл регистрации.
- При отсутствии записи, ошибке доступа или недоступном поле `run` завершается до запуска дочерней программы. Стандартные поля `username` и `password` могут быть пустыми.

## Использование из Go

Запустите [пример чтения](../examples/read-secret/main.go) из корня репозитория. Он использует файл, созданный командой `associate`, и подтверждает чтение без вывода значения.

**Linux**

```sh
go run ./examples/read-secret "${XDG_CONFIG_HOME:-$HOME/.config}/keepassxc-proxy-go/association.json" 'Demo/Example'
```

**Windows (PowerShell)**

```powershell
go run ./examples/read-secret "$env:APPDATA\keepassxc-proxy-go\association.json" 'Demo/Example'
```

В Go `keepassxc.Open(ctx, proxyPath)` открывает сессию. `Client.Associate()` создаёт данные регистрации для приватного хранения. `Client.GetSecret(association, entryPath, field)` читает поле, а `Client.Logins(association, siteURL)` ищет доступные записи по URL. Используйте каждый `Client` из одной горутины за раз и закройте сессию методом `Client.Close()`.
