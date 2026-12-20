// Command reciped is a tiny daemon shared by the recipes. Each recipe
// copies this folder. The supervisor sets CV_VAULT, CV_CONTROL_SOCKET and
// CV_DATA_DIR. Channel sockets are optional and named by the recipe.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "reciped: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	vault := strings.TrimSpace(os.Getenv("CV_VAULT"))
	controlPath := strings.TrimSpace(os.Getenv("CV_CONTROL_SOCKET"))
	if vault == "" || controlPath == "" {
		return errors.New("CV_VAULT and CV_CONTROL_SOCKET are required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	if err := removeStale(controlPath); err != nil {
		return err
	}
	control, err := net.Listen("unix", controlPath)
	if err != nil {
		return err
	}
	defer control.Close()
	defer os.Remove(controlPath)

	errc := make(chan error, 3)
	n := 1
	go func() { errc <- serveControl(ctx, control, vault) }()

	if path := strings.TrimSpace(os.Getenv("CV_CHANNEL_API_SOCKET")); path != "" {
		if err := removeStale(path); err != nil {
			return err
		}
		ln, err := net.Listen("unix", path)
		if err != nil {
			return err
		}
		defer ln.Close()
		defer os.Remove(path)
		n++
		srv := &http.Server{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = fmt.Fprintf(w, "recipe from %s\n", vault)
			}),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			err := srv.Serve(ln)
			if err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				errc <- err
				return
			}
			errc <- nil
		}()
		go func() {
			<-ctx.Done()
			_ = srv.Close()
		}()
	}

	if path := strings.TrimSpace(os.Getenv("CV_CHANNEL_ECHO_SOCKET")); path != "" {
		if err := removeStale(path); err != nil {
			return err
		}
		ln, err := net.Listen("unix", path)
		if err != nil {
			return err
		}
		defer ln.Close()
		defer os.Remove(path)
		n++
		go func() { errc <- serveEcho(ctx, ln, vault) }()
	}

	select {
	case <-ctx.Done():
		_ = control.Close()
		for i := 0; i < n; i++ {
			<-errc
		}
		return nil
	case err := <-errc:
		_ = control.Close()
		return err
	}
}

func serveEcho(ctx context.Context, ln net.Listener, vault string) error {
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
			return err
		}
		go func() {
			defer conn.Close()
			_, _ = fmt.Fprintf(conn, "recipe from %s\n", vault)
			_, _ = io.Copy(conn, conn)
		}()
	}
}

func serveControl(ctx context.Context, ln net.Listener, vault string) error {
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
			return err
		}
		go handleConn(conn, vault)
	}
}

func handleConn(conn net.Conn, vault string) {
	defer conn.Close()
	in := bufio.NewScanner(conn)
	for in.Scan() {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil || len(req.ID) == 0 {
			continue
		}
		var reply map[string]any
		switch req.Method {
		case "ping", "status":
			reply = map[string]any{
				"jsonrpc": "2.0",
				"id":      json.RawMessage(req.ID),
				"result":  map[string]any{"ok": true, "vault": vault},
			}
		default:
			reply = map[string]any{
				"jsonrpc": "2.0",
				"id":      json.RawMessage(req.ID),
				"error":   map[string]any{"code": -32601, "message": "method not found"},
			}
		}
		b, _ := json.Marshal(reply)
		_, _ = conn.Write(append(b, '\n'))
	}
}

func removeStale(path string) error {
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
