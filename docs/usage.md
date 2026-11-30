# Using KeePassXC Proxy for Go

English | [Русский](usage.ru.md)

First, [build the CLI and register the connection](../README.md#quick-start). The examples use a test entry at `Demo/Example` with the URL `https://service.example`. Set a username and password for the entry.

## Commands and options

```text
keepassxc-proxy-go associate [-proxy path] [-config file] [-timeout duration]
keepassxc-proxy-go get [-field name] [-proxy path] [-config file] [-timeout duration] entry-path
keepassxc-proxy-go run -url URL [-uuid UUID] [-env NAME=field]... [-proxy path] [-config file] [-timeout duration] -- command [args...]
```

| Option | Description |
| --- | --- |
| `-proxy path` | Absolute path to the `keepassxc-proxy` executable. |
| `-config file` | Path to the association file. Use the same path for `associate` and subsequent commands. |
| `-timeout duration` | Time allowed for KeePassXC requests and prompts. The default is `90s`. Other examples include `30s` and `2m`. |
| `get -field name` | Entry field to retrieve. The default is `password`. You can also use `username` or a custom field whose name starts with `KPH:` followed by a space. |
| `run -url URL` | URL to match using KeePassXC's rules. Use an HTTP or HTTPS URL without embedded credentials. |
| `run -uuid UUID` | Identifier from the entry properties. Use it when multiple entries match the URL. |
| `run -env NAME=field` | Maps an entry field to a child process environment variable. Repeat the option for additional fields. The default mapping is `KEEPASSXC_PASSWORD=password`. |

Place `get` options before the entry path. For `run`, put the executable and its arguments after `--`. The CLI exits with code `0` on success. `run` forwards the child process's exit code.

## Reading a field by entry path

Separate group names and the entry title with `/`. Omit the root group name. For an entry in the root group, use just its title. `get` expects one accessible entry and writes the field value to standard output without adding a newline.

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

The last two commands print their field values. To retrieve `KPH: API token`, create a custom attribute with that name and enable the option to return additional string fields in KeePassXC's Browser Integration settings. [KeePassXC guide to additional fields](https://keepassxc.org/docs/KeePassXC_UserGuide#_additional_fill_in_fields)

## Running a program with secrets

These commands check that both variables have values without printing them.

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

Replace the check command after `--` with your application. To pass a custom attribute, add `-env "APP_TOKEN=KPH: API token"`. The application and any processes that inherit its environment can read the secrets.

## Association file

| Platform | Default path |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/keepassxc-proxy-go/association.json`, or `$HOME/.config/keepassxc-proxy-go/association.json` if `XDG_CONFIG_HOME` is unset. |
| Windows | `%APPDATA%\keepassxc-proxy-go\association.json`. |

Use `-config` to select a separate association file for each database. Store these files in a private user directory on a filesystem that supports hard links. Choose an unused path for each new association. `associate` exits with an error if the chosen path already exists. Keep KeePassXC databases and association files out of Git, including association files with custom names.

## Limitations and troubleshooting

- Keep KeePassXC running with the database open and unlocked and Browser Integration enabled. KeePassXC controls entry permissions and may ask you to approve access.
- In KeePassXC 2.8.0, using `get` on an entry without a URL may crash KeePassXC after you approve access. Use the entry's website URL if it has one. Otherwise, set `https://keepassxc.invalid/` in the **URL** field or under **Browser Integration → Additional URLs**, then save the database. [Entry sorting in KeePassXC 2.8.0](https://github.com/keepassxreboot/keepassxc/blob/2.8.0/src/browser/BrowserService.cpp#L1175-L1239)
- `get` reserves `by-path/` in entry paths. If several entries match, specify a more precise path or give the entry a unique path. For URL lookups, `run -uuid` selects an entry by its UUID.
- If you see `context deadline exceeded`, check whether KeePassXC is waiting for confirmation. Increase `-timeout` if you need more time.
- If the proxy fails to start, pass its absolute path with `-proxy`. If KeePassXC rejects the association, check that the correct database is open and the CLI is reading its association file.
- If the entry is missing, access is denied, or a requested field is unavailable, `run` exits before starting the child process. The standard `username` and `password` fields can be empty.

## Using the Go library

Run the [Go example](../examples/read-secret/main.go) from the repository root. It uses the file created by `associate` and confirms that it read the field without printing its value.

**Linux**

```sh
go run ./examples/read-secret "${XDG_CONFIG_HOME:-$HOME/.config}/keepassxc-proxy-go/association.json" 'Demo/Example'
```

**Windows (PowerShell)**

```powershell
go run ./examples/read-secret "$env:APPDATA\keepassxc-proxy-go\association.json" 'Demo/Example'
```

Call `keepassxc.Open(ctx, proxyPath)` to open a session. `Client.Associate()` creates association credentials for private storage. `Client.GetSecret(association, entryPath, field)` reads a field by entry path, while `Client.Logins(association, siteURL)` looks up accessible entries by URL. Use each `Client` from one goroutine at a time and call `Client.Close()` when finished.
