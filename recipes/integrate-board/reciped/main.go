// Command reciped is Board's daemon. It accepts an integration: when its
// tab asks for items, it lists the plugins in the vault that provide
// v1/items and calls each one through the supervisor's integration
// socket (CV_INTEGRATION_SOCKET). Answers stay in the vault until Board
// chooses what to show.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const callItems = "v1/items"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "reciped: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	control := strings.TrimSpace(os.Getenv("CV_CONTROL_SOCKET"))
	integ := strings.TrimSpace(os.Getenv("CV_INTEGRATION_SOCKET"))
	if control == "" {
		return errors.New("CV_CONTROL_SOCKET is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	return serve(ctx, control, func(ctx context.Context, method string, _ json.RawMessage) (any, error) {
		switch method {
		case "items":
			return gather(ctx, integ)
		default:
			return nil, fmt.Errorf("method not found")
		}
	})
}

type item struct {
	From string `json:"from"`
	Text string `json:"text"`
}

// gather asks every provider of v1/items. A provider that fails is shown
// as an error row, not a failure of the whole list.
func gather(ctx context.Context, socket string) (any, error) {
	var listed struct {
		Providers []struct {
			Plugin string `json:"plugin"`
			Title  string `json:"title"`
		} `json:"providers"`
	}
	if err := ask(ctx, socket, map[string]any{"call": "providers", "for": callItems}, &listed); err != nil {
		return nil, err
	}
	items := []item{}
	for _, p := range listed.Providers {
		var answer struct {
			Items []string `json:"items"`
		}
		if err := ask(ctx, socket, map[string]any{"to": p.Plugin, "call": callItems, "params": map[string]any{}}, &answer); err != nil {
			items = append(items, item{From: p.Title, Text: "error: " + err.Error()})
			continue
		}
		for _, text := range answer.Items {
			items = append(items, item{From: p.Title, Text: text})
		}
	}
	return map[string]any{"providers": len(listed.Providers), "items": items}, nil
}

// ask writes one JSON line on the integration socket and reads one back:
// {"id":1,"result":...} or {"id":1,"error":{"message":...}}.
func ask(ctx context.Context, socket string, req map[string]any, out any) error {
	if socket == "" {
		return errors.New("no integration socket: the manifest accepts no calls")
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	req["id"] = 1
	line, _ := json.Marshal(req)
	if _, err := c.Write(append(line, '\n')); err != nil {
		return err
	}
	reply, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		return err
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(reply, &resp); err != nil {
		return err
	}
	if resp.Error != nil {
		return errors.New(resp.Error.Message)
	}
	return json.Unmarshal(resp.Result, out)
}
