package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	keepassxc "keepassxc-proxy-go"
)

const usage = `Usage:
  keepassxc-proxy-go associate [-proxy path] [-config file] [-timeout duration]
  keepassxc-proxy-go get [-field name] [-proxy path] [-config file] [-timeout duration] entry-path
  keepassxc-proxy-go run -url URL [-uuid UUID] [-env NAME=field]... [options] -- command [args...]

Fields: password, username, or a custom KeePassXC field named "KPH: ...".
Default field for get: password.
Default mapping: KEEPASSXC_PASSWORD=password.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx, os.Args[1:])
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return
	}
	var childExit *exec.ExitError
	if errors.As(err, &childExit) && childExit.ExitCode() >= 0 {
		os.Exit(childExit.ExitCode())
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(strings.TrimSpace(usage))
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(os.Stdout, usage)
		return nil
	}
	command := args[0]
	if command != "associate" && command != "get" && command != "run" {
		return errors.New(strings.TrimSpace(usage))
	}
	options := flag.NewFlagSet(command, flag.ContinueOnError)
	options.Usage = func() {
		fmt.Fprint(options.Output(), usage)
		options.PrintDefaults()
	}
	proxy := options.String("proxy", "", "path to keepassxc-proxy")
	config := options.String("config", "", "association file (default: user configuration directory)")
	timeout := options.Duration("timeout", 90*time.Second, "time allowed for KeePassXC requests and prompts")

	var siteURL, uuid, field string
	var bindings envBindings
	switch command {
	case "get":
		options.StringVar(&field, "field", "password", "entry field to return")
	case "run":
		options.StringVar(&siteURL, "url", "", "HTTP or HTTPS URL configured in the KeePassXC entry")
		options.StringVar(&uuid, "uuid", "", "entry UUID, required if several entries match")
		options.Var(&bindings, "env", "assign an entry field to a child environment variable (repeatable)")
	}
	if err := options.Parse(args[1:]); err != nil {
		return err
	}
	if *timeout <= 0 {
		return errors.New("-timeout must be positive")
	}
	path, err := configPath(*config)
	if err != nil {
		return err
	}
	if command == "associate" {
		if options.NArg() != 0 {
			return errors.New("associate takes no positional arguments")
		}
		return associate(ctx, *timeout, *proxy, path)
	}
	if command == "get" {
		if options.NArg() != 1 {
			return errors.New("specify exactly one entry path")
		}
		return getSecret(ctx, *timeout, *proxy, path, options.Arg(0), field)
	}

	target, err := url.Parse(siteURL)
	if err != nil || target.Hostname() == "" || target.User != nil ||
		(!strings.EqualFold(target.Scheme, "http") && !strings.EqualFold(target.Scheme, "https")) {
		return errors.New("-url must be an HTTP or HTTPS URL without user information")
	}
	if options.NArg() == 0 {
		return errors.New("specify the command to launch after --")
	}
	if uuid != "" && !hexUUID.MatchString(normalizeUUID(uuid)) {
		return errors.New("-uuid must be a 32-digit hexadecimal UUID")
	}
	child := exec.CommandContext(ctx, options.Arg(0), options.Args()[1:]...)
	if child.Err != nil {
		return child.Err
	}
	a, err := loadAssociation(path)
	if err != nil {
		return err
	}
	lookupCtx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	client, err := keepassxc.Open(lookupCtx, *proxy)
	if err != nil {
		return err
	}
	entries, err := client.Logins(a, siteURL)
	client.Close()
	if err != nil {
		return err
	}
	entry, err := selectEntry(entries, uuid)
	if err != nil {
		return err
	}
	if len(bindings) == 0 {
		bindings = envBindings{{name: "KEEPASSXC_PASSWORD", field: "password"}}
	}
	child.Env = child.Environ()
	for _, binding := range bindings {
		value, err := entry.Field(binding.field)
		if err != nil {
			return err
		}
		if strings.ContainsRune(value, '\x00') {
			return fmt.Errorf("KeePassXC field for %s contains a NUL byte", binding.name)
		}
		child.Env = append(child.Env, binding.name+"="+value)
	}
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	return child.Run()
}

func getSecret(ctx context.Context, timeout time.Duration, proxy, config, entryPath, field string) error {
	association, err := loadAssociation(config)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := keepassxc.Open(ctx, proxy)
	if err != nil {
		return err
	}
	defer client.Close()
	value, err := client.GetSecret(association, entryPath, field)
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, value)
	return err
}

func associate(ctx context.Context, timeout time.Duration, proxy, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return errors.New("association file already exists, use a different -config path")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".association-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := keepassxc.Open(lookupCtx, proxy)
	if err != nil {
		return err
	}
	defer client.Close()
	fmt.Fprintln(os.Stderr, "Confirm the connection in KeePassXC and save the database.")
	association, err := client.Associate()
	if err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(association); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// Publish the complete file without replacing a concurrent association.
	if err := os.Link(file.Name(), path); err != nil {
		return fmt.Errorf("save association: %w", err)
	}
	fmt.Fprintln(os.Stderr, "KeePassXC association saved.")
	return nil
}

func configPath(path string) (string, error) {
	if path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config directory (or specify -config): %w", err)
	}
	return filepath.Join(dir, "keepassxc-proxy-go", "association.json"), nil
}

func loadAssociation(path string) (keepassxc.Association, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return keepassxc.Association{}, fmt.Errorf("association file is missing, run associate with the same -config path: %w", err)
	}
	if err != nil {
		return keepassxc.Association{}, err
	}
	defer file.Close()
	const maxConfigSize = 8192
	data, err := io.ReadAll(io.LimitReader(file, maxConfigSize+1))
	if err != nil {
		return keepassxc.Association{}, err
	}
	var association keepassxc.Association
	if len(data) > maxConfigSize || json.Unmarshal(data, &association) != nil {
		return keepassxc.Association{}, errors.New("invalid KeePassXC association file")
	}
	return association, association.Validate()
}

func selectEntry(entries []keepassxc.Entry, uuid string) (keepassxc.Entry, error) {
	uuid = normalizeUUID(uuid)
	var selected keepassxc.Entry
	count := 0
	for _, entry := range entries {
		if uuid == "" || uuid == normalizeUUID(entry.UUID) {
			selected = entry
			count++
		}
	}
	switch count {
	case 0:
		return keepassxc.Entry{}, errors.New("no matching entries available, check the URL, UUID, and Browser Integration permissions")
	case 1:
		return selected, nil
	default:
		return keepassxc.Entry{}, errors.New("multiple entries match, select a unique entry with -uuid")
	}
}

func normalizeUUID(value string) string {
	value = strings.Trim(strings.TrimSpace(value), "{}")
	return strings.ToLower(strings.ReplaceAll(value, "-", ""))
}

type envBinding struct {
	name  string
	field string
}

type envBindings []envBinding

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var hexUUID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (b *envBindings) String() string { return "" }

func (b *envBindings) Set(arg string) error {
	name, field, ok := strings.Cut(arg, "=")
	if !ok || !envName.MatchString(name) {
		return errors.New("use -env NAME=password, NAME=username, or NAME=KPH: Custom field")
	}
	customName, custom := strings.CutPrefix(field, "KPH: ")
	if field != "password" && field != "username" && (!custom || strings.TrimSpace(customName) == "") {
		return errors.New("field must be password, username, or a named KPH: field")
	}
	for _, binding := range *b {
		if binding.name == name || (runtime.GOOS == "windows" && strings.EqualFold(binding.name, name)) {
			return errors.New("duplicate destination environment variable")
		}
	}
	*b = append(*b, envBinding{name: name, field: field})
	return nil
}
