package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
)

// handler answers one JSON-RPC method.
type handler func(ctx context.Context, method string, params json.RawMessage) (any, error)

// serve answers newline-delimited JSON-RPC 2.0 on the control socket. The
// app and, for a provider, the supervisor's relay both write here.
func serve(ctx context.Context, path string, h handler) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(path)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go serveConn(ctx, c, h)
	}
}

func serveConn(ctx context.Context, c net.Conn, h handler) {
	defer c.Close()
	var mu sync.Mutex
	in := bufio.NewScanner(c)
	in.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for in.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil || len(req.ID) == 0 {
			continue // notifications and junk get no reply
		}
		go func() {
			resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
			if result, err := h(ctx, req.Method, req.Params); err != nil {
				resp["error"] = map[string]any{"code": -32601, "message": err.Error()}
			} else {
				resp["result"] = result
			}
			line, _ := json.Marshal(resp)
			mu.Lock()
			defer mu.Unlock()
			_, _ = c.Write(append(line, '\n'))
		}()
	}
}
