package keepassxc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/nacl/box"
)

const fixtureProxy = "KEEPASSXC_GO_TEST_PROXY"
const fixtureShutdownMarker = "KEEPASSXC_GO_TEST_SHUTDOWN_MARKER"
const fixtureURL = "https://service.example"
const fixturePath = "Работа/Сервисы/API #1?"

func TestMain(m *testing.M) {
	if os.Getenv(fixtureProxy) == "1" {
		if err := serveFixture(); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAssociateAndReadInNewSession(t *testing.T) {
	t.Setenv(fixtureProxy, "1")
	shutdownMarker := filepath.Join(t.TempDir(), "shutdown")
	t.Setenv(fixtureShutdownMarker, shutdownMarker)
	proxy, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	first, err := Open(ctx, proxy)
	if err != nil {
		t.Fatal(err)
	}
	a, err := first.Associate()
	first.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shutdownMarker); err != nil {
		t.Fatalf("proxy did not shut down on stdin EOF: %v", err)
	}

	second, err := Open(ctx, proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	entries, err := second.Logins(a, fixtureURL)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Username != "fixture-user" ||
		entries[0].Password != "fixture-password" || len(entries[0].CustomFields) != 1 ||
		entries[0].CustomFields[0]["KPH: API token"] != "fixture-token" {
		t.Fatal("unexpected test credentials")
	}
	entries, err = second.Logins(a, "https://missing.example")
	if len(entries) != 0 || err != nil {
		t.Fatalf("expected no matches, got %d entries and error %v", len(entries), err)
	}

	for _, test := range []struct {
		name, path, field, want string
	}{
		{name: "password", path: "/" + fixturePath, want: "fixture-password"},
		{name: "username", path: fixturePath, field: "username", want: "fixture-user"},
		{name: "custom", path: fixturePath, field: "KPH: API token", want: "fixture-token"},
		{name: "missing field", path: fixturePath, field: "KPH: missing"},
		{name: "missing path", path: "Missing"},
		{name: "ambiguous path", path: "Duplicate"},
		{name: "unsafe suffix", path: "Group/by-path/" + fixturePath},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, err := second.GetSecret(a, test.path, test.field)
			if test.want == "" {
				if err == nil || value != "" {
					t.Fatal("expected failure without a secret value")
				}
				return
			}
			if err != nil || value != test.want {
				t.Fatalf("could not read expected test field (error: %v)", err)
			}
		})
	}
}

func serveFixture() error {
	var handshake envelope
	if err := readFrame(os.Stdin, &handshake); err != nil {
		return err
	}
	if handshake.Action != "change-public-keys" || handshake.ClientID == "" {
		return errors.New("missing handshake")
	}
	clientPublic, err := decodeKey(handshake.PublicKey)
	if err != nil {
		return err
	}
	serverPublic, serverPrivate, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err := writeFrame(os.Stdout, envelope{
		Action: handshake.Action, PublicKey: encode(serverPublic[:]), Success: "true",
		Nonce: encode(fixtureNextNonce(handshake.Nonce)),
	}); err != nil {
		return err
	}

	var tested Association
	for {
		var request envelope
		if err := readFrame(os.Stdin, &request); err != nil {
			if errors.Is(err, io.EOF) {
				if marker := os.Getenv(fixtureShutdownMarker); marker != "" {
					return os.WriteFile(marker, nil, 0o600)
				}
				return nil
			}
			return err
		}
		nonce, _ := base64.StdEncoding.DecodeString(request.Nonce)
		ciphertext, _ := base64.StdEncoding.DecodeString(request.Message)
		if request.ClientID != handshake.ClientID || len(nonce) != 24 {
			return errors.New("invalid session or nonce")
		}
		plaintext, ok := box.Open(nil, ciphertext, (*[24]byte)(nonce), &clientPublic, serverPrivate)
		var fields struct {
			Action string        `json:"action"`
			ID     string        `json:"id"`
			Key    string        `json:"key"`
			IDKey  string        `json:"idKey"`
			URL    string        `json:"url"`
			Keys   []Association `json:"keys"`
		}
		if !ok || json.Unmarshal(plaintext, &fields) != nil || fields.Action != request.Action {
			return errors.New("invalid encrypted request")
		}
		nonce = fixtureNextNonce(request.Nonce)
		result := reply{Success: "true", Nonce: encode(nonce), ID: "test-client"}
		switch request.Action {
		case "associate":
			if fields.Key != handshake.PublicKey || fields.IDKey == fields.Key {
				return errors.New("invalid association keys")
			}
			if _, err := decodeKey(fields.IDKey); err != nil {
				return err
			}
		case "test-associate":
			tested = Association{ID: fields.ID, Key: fields.Key}
			if tested.ID != result.ID || tested.Validate() != nil {
				return errors.New("invalid association")
			}
		case "get-logins":
			if tested.ID == "" || request.ClientID != handshake.ClientID ||
				!slices.Equal(fields.Keys, []Association{tested}) {
				return errors.New("missing association in login request")
			}
			if fields.URL != fixtureURL && fields.URL != "keepassxc://by-path/"+fixturePath &&
				fields.URL != "keepassxc://by-path/Duplicate" {
				if err := writeFrame(os.Stdout, envelope{Action: request.Action, ErrorCode: json.RawMessage(`"15"`)}); err != nil {
					return err
				}
				continue
			}
			if err := writeFrame(os.Stdout, envelope{Action: "database-unlocked"}); err != nil {
				return err
			}
			result.Entries = []Entry{{
				UUID: "0123456789abcdef0123456789abcdef", Username: "fixture-user", Password: "fixture-password",
				CustomFields: []map[string]string{{"KPH: API token": "fixture-token"}},
			}}
			if fields.URL == "keepassxc://by-path/Duplicate" {
				result.Entries = append(result.Entries, Entry{Password: "other-fixture-password"})
			}
		default:
			return fmt.Errorf("unexpected action %q", request.Action)
		}
		payload, err := json.Marshal(result)
		if err != nil {
			return err
		}
		ciphertext = box.Seal(nil, payload, (*[24]byte)(nonce), &clientPublic, serverPrivate)
		if err := writeFrame(os.Stdout, envelope{
			Action: request.Action, Nonce: result.Nonce, Message: encode(ciphertext),
		}); err != nil {
			return err
		}
	}
}

func fixtureNextNonce(encoded string) []byte {
	nonce, _ := base64.StdEncoding.DecodeString(encoded)
	for offset := 0; offset < 24; offset += 8 {
		word := binary.LittleEndian.Uint64(nonce[offset:]) + 1
		binary.LittleEndian.PutUint64(nonce[offset:], word)
		if word != 0 {
			break
		}
	}
	return nonce
}
