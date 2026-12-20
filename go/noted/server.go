// noted listens on two unix sockets the vault supervisor creates:
//
//   - CV_CONTROL_SOCKET: newline-delimited JSON-RPC 2.0. plugin.wasm
//     reaches this through the host call daemon. Methods are status,
//     ping, check and setNote.
//   - CV_CHANNEL_SECRET_SOCKET: the secret channel named in the
//     manifest. The app writes askSecret bytes here. plugin.wasm never
//     sees those bytes.
//
// Slow work must not block the control reply. check answers at once
// with started:true, then finishCheck writes a JSON-RPC notification
// named checkDone. The app delivers that as ui kind notify.
package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	jsonrpcVersion     = "2.0"
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	maxControlLine     = 1 << 20
)

// config is the daemon's runtime settings, taken from the environment
// the supervisor sets when the vault unlocks.
type config struct {
	Vault         string
	ControlSocket string
	SecretSocket  string
	DataDir       string
	Now           func() time.Time
	state         *notedRuntime
}

// notedRuntime is the in-memory note and whether a token has arrived.
// persist writes the same fields under CV_DATA_DIR. The token bytes
// themselves are never stored and never returned on control.
type notedRuntime struct {
	mu    sync.Mutex
	note  string
	token bool
}

func (cfg *config) runtime() *notedRuntime {
	if cfg.state == nil {
		cfg.state = &notedRuntime{}
	}
	return cfg.state
}

// configFromEnv reads the four variables every noted process needs.
// A missing value is a start failure: the supervisor always sets them.
func configFromEnv(getenv func(string) string) (config, error) {
	cfg := config{
		Vault:         strings.TrimSpace(getenv("CV_VAULT")),
		ControlSocket: strings.TrimSpace(getenv("CV_CONTROL_SOCKET")),
		SecretSocket:  strings.TrimSpace(getenv("CV_CHANNEL_SECRET_SOCKET")),
		DataDir:       strings.TrimSpace(getenv("CV_DATA_DIR")),
		Now:           time.Now,
	}
	if cfg.Vault == "" {
		return config{}, errors.New("CV_VAULT is empty")
	}
	if cfg.ControlSocket == "" {
		return config{}, errors.New("CV_CONTROL_SOCKET is empty")
	}
	if cfg.SecretSocket == "" {
		return config{}, errors.New("CV_CHANNEL_SECRET_SOCKET is empty")
	}
	if cfg.DataDir == "" {
		return config{}, errors.New("CV_DATA_DIR is empty")
	}
	return cfg, nil
}

// serve listens on the control and secret sockets until ctx is cancelled.
func serve(ctx context.Context, cfg config) error {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if err := cfg.loadState(); err != nil {
		return err
	}
	if err := removeStaleSocket(cfg.ControlSocket); err != nil {
		return fmt.Errorf("control socket: %w", err)
	}
	if err := removeStaleSocket(cfg.SecretSocket); err != nil {
		return fmt.Errorf("secret socket: %w", err)
	}

	control, err := net.Listen("unix", cfg.ControlSocket)
	if err != nil {
		return fmt.Errorf("listen control: %w", err)
	}
	defer control.Close()
	defer os.Remove(cfg.ControlSocket)

	secretLn, err := net.Listen("unix", cfg.SecretSocket)
	if err != nil {
		return fmt.Errorf("listen secret: %w", err)
	}
	defer secretLn.Close()
	defer os.Remove(cfg.SecretSocket)

	errc := make(chan error, 2)
	go func() { errc <- serveControl(ctx, control, &cfg) }()
	go func() { errc <- serveSecret(ctx, secretLn, &cfg) }()

	select {
	case <-ctx.Done():
		_ = control.Close()
		_ = secretLn.Close()
		<-errc
		<-errc
		return nil
	case err := <-errc:
		_ = control.Close()
		_ = secretLn.Close()
		<-errc
		if err != nil {
			return err
		}
		return errors.New("server stopped")
	}
}

// serveSecret reads askSecret deliveries: a 4-byte big-endian length,
// then that many bytes. The daemon writes ok\n and closes. The value
// stays in this process. plugin.wasm only learns delivered or cancelled
// from the host call askSecret.
func serveSecret(ctx context.Context, ln net.Listener, cfg *config) error {
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("secret accept: %w", err)
		}
		go func() {
			defer conn.Close()
			var hdr [4]byte
			if _, err := io.ReadFull(conn, hdr[:]); err != nil {
				return
			}
			n := binary.BigEndian.Uint32(hdr[:])
			if n > 64<<10 {
				return
			}
			body := make([]byte, n)
			if _, err := io.ReadFull(conn, body); err != nil {
				return
			}
			writeTestSecret(body)
			cfg.markToken()
			_, _ = io.WriteString(conn, "ok\n")
		}()
	}
}

// serveControl accepts plugin.wasm calls forwarded by the app. Each
// connection is newline-delimited JSON-RPC.
func serveControl(ctx context.Context, ln net.Listener, cfg *config) error {
	var wg sync.WaitGroup
	defer wg.Wait()

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("control accept: %w", err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveControlConn(conn, cfg)
		}()
	}
}

type controlConn struct {
	conn net.Conn
	mu   sync.Mutex
}

func (c *controlConn) write(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.conn.Write(append(b, '\n'))
	return err
}

// serveControlConn handles one control connection. After a check
// request is answered, finishCheck runs in the background so the
// reply is not delayed by the slow work.
func serveControlConn(conn net.Conn, cfg *config) {
	defer conn.Close()
	out := &controlConn{conn: conn}
	in := bufio.NewScanner(conn)
	in.Buffer(make([]byte, 0, 64*1024), maxControlLine)
	for in.Scan() {
		line := append([]byte(nil), in.Bytes()...)
		reply := handleRPC(line, cfg)
		if reply != nil {
			if err := out.write(reply); err != nil {
				return
			}
		}
		if isCheck(line) {
			go finishCheck(out, cfg)
		}
	}
}

func isCheck(line []byte) bool {
	var req rpcRequest
	if err := json.Unmarshal(bytesTrimSpace(line), &req); err != nil {
		return false
	}
	return req.Method == "check" && len(req.ID) > 0
}

// finishCheck notifies plugin.wasm that the slow check finished. The
// app delivers this as ui kind notify, name checkDone, with values
// taken from params. The busy view stays up until that notify arrives.
func finishCheck(out *controlConn, cfg *config) {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	note, err := json.Marshal(map[string]any{
		"jsonrpc": jsonrpcVersion,
		"method":  "checkDone",
		"params": map[string]any{
			"ok":    true,
			"vault": cfg.Vault,
			"time":  now().UTC().Format(time.RFC3339),
			"text":  "noted is up in " + cfg.Vault,
		},
	})
	if err != nil {
		return
	}
	_ = out.write(note)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// handleRPC answers one control request. status and ping report the
// vault and the saved note. check returns started:true at once.
// setNote stores the form title. None of these methods return the
// askSecret token.
func handleRPC(line []byte, cfg *config) []byte {
	line = bytesTrimSpace(line)
	if len(line) == 0 {
		return nil
	}
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return marshalRPC(rpcResponse{
			JSONRPC: jsonrpcVersion,
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: codeParseError, Message: "parse error"},
		})
	}
	if req.JSONRPC != jsonrpcVersion || req.Method == "" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		if len(req.ID) == 0 {
			return nil
		}
		return marshalRPC(rpcResponse{
			JSONRPC: jsonrpcVersion,
			ID:      id,
			Error:   &rpcError{Code: codeInvalidRequest, Message: "invalid request"},
		})
	}
	if len(req.ID) == 0 {
		return nil
	}

	switch req.Method {
	case "ping", "status":
		note, hasToken := cfg.snapshot()
		return marshalRPC(rpcResponse{
			JSONRPC: jsonrpcVersion,
			ID:      req.ID,
			Result: map[string]any{
				"ok":       true,
				"vault":    cfg.Vault,
				"note":     note,
				"hasToken": hasToken,
			},
		})
	case "check":
		return marshalRPC(rpcResponse{
			JSONRPC: jsonrpcVersion,
			ID:      req.ID,
			Result:  map[string]any{"started": true},
		})
	case "setNote":
		var params struct {
			Title string `json:"title"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}
		cfg.setNote(params.Title)
		return marshalRPC(rpcResponse{
			JSONRPC: jsonrpcVersion,
			ID:      req.ID,
			Result:  map[string]any{"ok": true, "note": params.Title},
		})
	default:
		return marshalRPC(rpcResponse{
			JSONRPC: jsonrpcVersion,
			ID:      req.ID,
			Error:   &rpcError{Code: codeMethodNotFound, Message: "method not found"},
		})
	}
}

func marshalRPC(resp rpcResponse) []byte {
	b, err := json.Marshal(resp)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"internal error"}}`)
	}
	return b
}

func removeStaleSocket(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s exists and is not a socket", path)
	}
	return os.Remove(path)
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

type notedState struct {
	Note     string `json:"note"`
	HasToken bool   `json:"hasToken"`
}

func (cfg *config) statePath() string {
	return filepath.Join(cfg.DataDir, "state.json")
}

// loadState restores the note from CV_DATA_DIR after a vault restart.
func (cfg *config) loadState() error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	if err := os.Chmod(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	body, err := os.ReadFile(cfg.statePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("data dir: %w", err)
	}
	var st notedState
	if err := json.Unmarshal(body, &st); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	rt := cfg.runtime()
	rt.mu.Lock()
	rt.note = st.Note
	rt.token = st.HasToken
	rt.mu.Unlock()
	return nil
}

func (cfg *config) persist() {
	note, hasToken := cfg.snapshot()
	body, err := json.Marshal(notedState{Note: note, HasToken: hasToken})
	if err != nil {
		return
	}
	_ = os.WriteFile(cfg.statePath(), append(body, '\n'), 0o600)
}

func (cfg *config) snapshot() (string, bool) {
	rt := cfg.runtime()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.note, rt.token
}

func (cfg *config) setNote(title string) {
	rt := cfg.runtime()
	rt.mu.Lock()
	rt.note = title
	rt.mu.Unlock()
	cfg.persist()
}

// markToken records that a secret arrived. The bytes are discarded
// after writeTestSecret, which is a no-op outside a fakes build.
func (cfg *config) markToken() {
	rt := cfg.runtime()
	rt.mu.Lock()
	rt.token = true
	rt.mu.Unlock()
	cfg.persist()
}
