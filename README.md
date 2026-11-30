# KeePassXC Proxy for Go

English | [Русский](README.ru.md)

A CLI and Go library for reading secrets from an unlocked KeePassXC database through the bundled `keepassxc-proxy`. Use `get` to read a field by entry path or `run` to find an entry by URL and pass selected fields to a child process as environment variables.

## Build

With Go 1.25.0 or later, run the build script from the repository root.

| Platform | Command | Output |
| --- | --- | --- |
| Linux | `sh ./build.sh` | `dist/keepassxc-proxy-go` |
| Windows (PowerShell) | `.\build.bat` | `dist/keepassxc-proxy-go.exe` |

Each script sets the target OS and builds the CLI into `dist` with CGO disabled. Set `GOARCH` before building to target a different architecture. Rebuilding for the same OS overwrites that OS's binary.

## Quick start

1. Install KeePassXC with its bundled `keepassxc-proxy` and enable **Settings → Browser Integration**. The CLI connects through the proxy directly. [KeePassXC User Guide](https://keepassxc.org/docs/KeePassXC_UserGuide#_browser_integration)
2. Start KeePassXC, then open and unlock your database. To try the commands below, create a test entry named `Example` in a group named `Demo`. Set a password and use `https://service.example` as the URL.
3. Run `associate`, name the connection in the KeePassXC prompt, confirm it, and save the database.
4. Run `get` and approve access to the entry if KeePassXC prompts you. The commands below discard the field value and display the exit code. Code `0` means the CLI retrieved the field.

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

The CLI looks up `keepassxc-proxy` in `PATH`. On Windows it also checks `%ProgramFiles%\KeePassXC\keepassxc-proxy.exe`. For a different location, pass `-proxy`. Keep `association.json` in a private user directory because it contains the connection credentials.

## Documentation

- [Command reference, examples, association files, limitations, and troubleshooting](docs/usage.md)
- [Read a secret from Go](examples/read-secret/main.go)
- [KeePassXC browser integration protocol](https://github.com/keepassxreboot/keepassxc-browser/blob/develop/keepassxc-protocol.md)

## Testing

`go test ./...` uses a simulated proxy. To check the CLI against a running KeePassXC instance, follow the quick start above or run `test.bat "Demo/Example"` in `cmd.exe`.
