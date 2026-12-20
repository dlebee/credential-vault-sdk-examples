// Command reciped is Feed's daemon. It provides an integration: the
// supervisor sends Board's call to it as an ordinary JSON-RPC request on
// its control socket, with the full call name as the method. The vault
// refuses that method from the Mac, so only Board can ask for it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

// callItems is Board's namespace (example/recipe-board) plus the call.
const callItems = "example/recipe-board/v1/items"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "reciped: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	vault := strings.TrimSpace(os.Getenv("CV_VAULT"))
	control := strings.TrimSpace(os.Getenv("CV_CONTROL_SOCKET"))
	if control == "" {
		return errors.New("CV_CONTROL_SOCKET is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	return serve(ctx, control, func(_ context.Context, method string, _ json.RawMessage) (any, error) {
		switch method {
		case callItems:
			return map[string]any{"items": []string{
				"hello from Feed in " + vault,
				"this answer went daemon to daemon",
			}}, nil
		case "status":
			return map[string]any{"ok": true}, nil
		default:
			return nil, fmt.Errorf("method not found")
		}
	})
}
