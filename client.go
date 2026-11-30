// Package keepassxc reads credentials using the KeePassXC browser protocol.
package keepassxc

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/nacl/box"
)

const maxFrame = 1024 * 1024
const proxyShutdownTimeout = 2 * time.Second

const (
	codeDatabaseLocked = 1
	codeNotConnected   = 5
	codeAccessDenied   = 6
	codeAssociation    = 8
	codeNoLogins       = 15
)

// Association is the reusable credential granted by KeePassXC. Store it privately.
type Association struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// Validate checks the format of a stored association.
func (a Association) Validate() error {
	if strings.TrimSpace(a.ID) == "" {
		return errors.New("association ID is missing")
	}
	if _, err := decodeKey(a.Key); err != nil {
		return errors.New("association key is invalid")
	}
	return nil
}

// Entry contains credentials KeePassXC authorized for the requested URL.
type Entry struct {
	UUID         string              `json:"uuid"`
	Name         string              `json:"name"`
	Username     string              `json:"login"`
	Password     string              `json:"password"`
	CustomFields []map[string]string `json:"stringFields"`
}

// Field returns the password, username, or a custom "KPH: " field.
func (e Entry) Field(name string) (string, error) {
	switch name {
	case "password":
		return e.Password, nil
	case "username":
		return e.Username, nil
	}
	for _, fields := range e.CustomFields {
		if value, ok := fields[name]; ok {
			return value, nil
		}
	}
	return "", fmt.Errorf("KeePassXC field %q is unavailable", name)
}

// Client owns a proxy process. Use a Client from one goroutine at a time.
type Client struct {
	ctx       context.Context
	cmd       *exec.Cmd
	input     io.WriteCloser
	output    io.ReadCloser
	id        string
	publicKey string
	sharedKey [32]byte
}

type envelope struct {
	Action    string          `json:"action"`
	ClientID  string          `json:"clientID,omitempty"`
	PublicKey string          `json:"publicKey,omitempty"`
	Message   string          `json:"message,omitempty"`
	Nonce     string          `json:"nonce,omitempty"`
	Success   string          `json:"success,omitempty"`
	ErrorCode json.RawMessage `json:"errorCode,omitempty"`
}

type reply struct {
	Success string  `json:"success"`
	Nonce   string  `json:"nonce"`
	ID      string  `json:"id"`
	Entries []Entry `json:"entries"`
}

type protocolError struct {
	action string
	code   int
}

func (e *protocolError) Error() string {
	var message string
	switch e.code {
	case codeDatabaseLocked:
		message = "open and unlock the database in KeePassXC"
	case codeNotConnected:
		message = "start KeePassXC and enable Browser Integration"
	case codeAccessDenied:
		message = "request cancelled or denied in KeePassXC"
	case codeAssociation:
		message = "association rejected by KeePassXC, check the database and association file"
	case codeNoLogins:
		message = "no matching entries are available in KeePassXC"
	default:
		message = "KeePassXC rejected the request"
	}
	return fmt.Sprintf("%s: %s (code %d)", e.action, message, e.code)
}

// Open starts keepassxc-proxy and negotiates a fresh encrypted session.
// The context controls the whole session, including any desktop prompts.
// Pass an empty proxy path to use PATH or the standard Windows install directory.
func Open(ctx context.Context, proxy string) (*Client, error) {
	if proxy == "" {
		proxy = "keepassxc-proxy"
		if _, err := exec.LookPath(proxy); errors.Is(err, exec.ErrNotFound) && runtime.GOOS == "windows" {
			path := filepath.Join(os.Getenv("ProgramFiles"), "KeePassXC", "keepassxc-proxy.exe")
			if filepath.IsAbs(path) {
				proxy = path
			}
		}
	}

	privateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate session key: %w", err)
	}
	nonce := randomNonce()
	cmd := exec.CommandContext(ctx, proxy)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, fmt.Errorf("start keepassxc-proxy (use -proxy to specify its path): %w", err)
	}

	clientID := randomNonce()
	c := &Client{
		ctx: ctx, cmd: cmd, input: input, output: output,
		id: encode(clientID[:]), publicKey: encode(privateKey.PublicKey().Bytes()),
	}
	response, err := c.exchange(envelope{
		Action: "change-public-keys", PublicKey: c.publicKey, Nonce: encode(nonce[:]),
	})
	if err == nil {
		err = c.setPeerKey(response, nonce, privateKey)
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) setPeerKey(response envelope, nonce [24]byte, privateKey *ecdh.PrivateKey) error {
	if response.Success != "true" || response.Nonce != nextNonce(nonce) {
		return errors.New("change-public-keys: invalid response from KeePassXC")
	}
	key, err := decodeKey(response.PublicKey)
	if err != nil {
		return fmt.Errorf("change-public-keys: %w", err)
	}
	peerKey, err := ecdh.X25519().NewPublicKey(key[:])
	if err != nil {
		return errors.New("change-public-keys: invalid public key")
	}
	// Reject low-order points before NaCl precomputes the shared key.
	if _, err = privateKey.ECDH(peerKey); err != nil {
		return errors.New("change-public-keys: invalid public key")
	}
	box.Precompute(&c.sharedKey, &key, (*[32]byte)(privateKey.Bytes()))
	return nil
}

// Close releases the proxy process. The KeePassXC application stays open.
func (c *Client) Close() {
	cmd := c.cmd
	if cmd == nil {
		return
	}
	c.cmd = nil
	// The native proxy exits when stdin closes. Give it time to close its
	// local connection normally before forcing cleanup of a stuck process.
	c.input.Close()
	shutdown := time.AfterFunc(proxyShutdownTimeout, func() { cmd.Process.Kill() })
	defer shutdown.Stop()
	cmd.Wait() // Reap the proxy even when the context already stopped it.
	clear(c.sharedKey[:])
}

// Associate prompts the user to register this client with the open database.
func (c *Client) Associate() (Association, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return Association{}, fmt.Errorf("generate association key: %w", err)
	}
	association := Association{Key: encode(key.PublicKey().Bytes())}
	response, err := c.request("associate", map[string]any{
		"key": c.publicKey, "idKey": association.Key,
	})
	if err != nil {
		return Association{}, err
	}
	association.ID = response.ID
	if err := association.Validate(); err != nil {
		return Association{}, fmt.Errorf("associate: %w", err)
	}
	return association, nil
}

// Logins returns entries matching siteURL and authorized for the association.
// An empty result means KeePassXC made no matching credentials available.
func (c *Client) Logins(a Association, siteURL string) ([]Entry, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(siteURL) == "" {
		return nil, errors.New("entry URL is required")
	}
	response, err := c.request("test-associate", map[string]any{"id": a.ID, "key": a.Key})
	if err != nil {
		return nil, err
	}
	if response.ID != a.ID {
		return nil, errors.New("test-associate: unexpected association ID")
	}
	response, err = c.request("get-logins", map[string]any{
		"id": a.ID, "url": siteURL, "keys": []Association{a},
	})
	var rejected *protocolError
	if errors.As(err, &rejected) && rejected.code == codeNoLogins {
		return nil, nil
	}
	return response.Entries, err
}

// GetSecret returns a field from one authorized entry by its path relative to
// the database root. An empty field selects the password.
func (c *Client) GetSecret(a Association, entryPath, field string) (string, error) {
	entryPath = strings.TrimPrefix(entryPath, "/")
	if strings.TrimSpace(entryPath) == "" {
		return "", errors.New("entry path is required")
	}
	// KeePassXC uses a literal suffix match. A second marker could select a
	// shorter entry path, including when the requested entry does not exist.
	if strings.Contains(entryPath, "by-path/") {
		return "", errors.New("entry path contains the reserved sequence by-path/")
	}
	entries, err := c.Logins(a, "keepassxc://by-path/"+entryPath)
	if err != nil {
		return "", err
	}
	switch len(entries) {
	case 0:
		return "", errors.New("no accessible KeePassXC entry matches the path")
	case 1:
		if field == "" {
			field = "password"
		}
		return entries[0].Field(field)
	default:
		return "", errors.New("multiple KeePassXC entries match the path")
	}
}

func (c *Client) request(action string, fields map[string]any) (reply, error) {
	fields["action"] = action
	plaintext, err := json.Marshal(fields)
	if err != nil {
		return reply{}, fmt.Errorf("%s: encode request: %w", action, err)
	}
	nonce := randomNonce()
	ciphertext := box.SealAfterPrecomputation(nil, plaintext, &nonce, &c.sharedKey)
	clear(plaintext)
	response, err := c.exchange(envelope{
		Action: action, Message: encode(ciphertext), Nonce: encode(nonce[:]),
	})
	if err != nil {
		return reply{}, err
	}
	expected := nextNonce(nonce)
	if response.Nonce != expected {
		return reply{}, fmt.Errorf("%s: invalid response nonce", action)
	}
	ciphertext, err = base64.StdEncoding.DecodeString(response.Message)
	if err != nil {
		return reply{}, fmt.Errorf("%s: invalid encrypted response", action)
	}
	increment(&nonce)
	plaintext, ok := box.OpenAfterPrecomputation(nil, ciphertext, &nonce, &c.sharedKey)
	if !ok {
		return reply{}, fmt.Errorf("%s: could not authenticate KeePassXC response", action)
	}
	defer clear(plaintext)
	var result reply
	if err := json.Unmarshal(plaintext, &result); err != nil || result.Success != "true" || result.Nonce != expected {
		return reply{}, fmt.Errorf("%s: invalid decrypted response", action)
	}
	return result, nil
}

func (c *Client) exchange(request envelope) (envelope, error) {
	if c.cmd == nil {
		return envelope{}, errors.New("KeePassXC client is closed")
	}
	request.ClientID = c.id
	if err := writeFrame(c.input, request); err != nil {
		return envelope{}, c.transportError(request.Action, err)
	}
	for {
		var response envelope
		if err := readFrame(c.output, &response); err != nil {
			return envelope{}, c.transportError(request.Action, err)
		}
		switch response.Action {
		case "database-locked", "database-unlocked":
			continue
		case request.Action:
			if len(response.ErrorCode) > 0 {
				code, _ := strconv.Atoi(strings.Trim(string(response.ErrorCode), `"`))
				return envelope{}, &protocolError{action: request.Action, code: code}
			}
			return response, nil
		default:
			return envelope{}, fmt.Errorf("%s: unexpected proxy response", request.Action)
		}
	}
}

func (c *Client) transportError(action string, err error) error {
	if contextErr := c.ctx.Err(); contextErr != nil {
		if errors.Is(contextErr, context.DeadlineExceeded) && action == "get-logins" {
			return fmt.Errorf("%s: %w (check KeePassXC for an entry access prompt, then retry)", action, contextErr)
		}
		return fmt.Errorf("%s: %w", action, contextErr)
	}
	return fmt.Errorf("%s: proxy communication failed, check that KeePassXC is running with Browser Integration enabled: %w", action, err)
}

func writeFrame(w io.Writer, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(payload) == 0 || len(payload) > maxFrame {
		return errors.New("invalid native message size")
	}
	frame := binary.NativeEndian.AppendUint32(make([]byte, 0, 4+len(payload)), uint32(len(payload)))
	frame = append(frame, payload...)
	n, err := w.Write(frame)
	if n != len(frame) && err == nil {
		return io.ErrShortWrite
	}
	return err
}

func readFrame(r io.Reader, value any) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	size := binary.NativeEndian.Uint32(header[:])
	if size == 0 || size > maxFrame {
		return errors.New("invalid native message size")
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return err
	}
	if err := json.Unmarshal(payload, value); err != nil {
		return errors.New("invalid native message JSON")
	}
	return nil
}

func randomNonce() (nonce [24]byte) {
	rand.Read(nonce[:]) // Go 1.25 guarantees that crypto/rand.Read fills the buffer.
	return nonce
}

func nextNonce(nonce [24]byte) string {
	increment(&nonce)
	return encode(nonce[:])
}

func increment(nonce *[24]byte) {
	for i := range nonce {
		nonce[i]++
		if nonce[i] != 0 {
			return
		}
	}
}

func encode(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

func decodeKey(value string) ([32]byte, error) {
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(key) != 32 {
		return [32]byte{}, errors.New("invalid KeePassXC public key")
	}
	return [32]byte(key), nil
}
