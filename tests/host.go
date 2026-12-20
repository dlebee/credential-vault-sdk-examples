package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/dlebee/credential-vault/spec/protocol"
)

// fakeHost answers plugin.wasm host calls without a vault.
type fakeHost struct {
	mu     sync.Mutex
	store  map[string]string
	audits []string
	logs   []string
	calls  []string
}

func newFakeHost() *fakeHost {
	return &fakeHost{store: map[string]string{}}
}

func (h *fakeHost) Handle(_ context.Context, req json.RawMessage) (json.RawMessage, error) {
	msg, err := protocol.Decode(req)
	if err != nil {
		return nil, err
	}
	switch msg.Kind() {
	case protocol.KindNotification:
		note, err := msg.Notification()
		if err != nil {
			return nil, err
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		switch note.Method {
		case protocol.MethodAudit:
			params, err := note.DecodeAudit()
			if err != nil {
				return nil, err
			}
			h.audits = append(h.audits, params.Event)
		case protocol.MethodLog:
			params, err := note.DecodeLog()
			if err != nil {
				return nil, err
			}
			h.logs = append(h.logs, params.Message)
		default:
			return nil, fmt.Errorf("unexpected notification %s", note.Method)
		}
		return nil, nil
	case protocol.KindRequest:
		got, err := msg.Request()
		if err != nil {
			return nil, err
		}
		h.mu.Lock()
		h.calls = append(h.calls, got.Method)
		h.mu.Unlock()
		result, err := h.answer(got)
		if err != nil {
			resp, rerr := protocol.NewErrorResponse(got.ID, protocol.Error{Code: protocol.CodeInternalError, Message: err.Error()})
			if rerr != nil {
				return nil, rerr
			}
			return json.Marshal(resp)
		}
		resp, err := protocol.NewResult(got.ID, result)
		if err != nil {
			return nil, err
		}
		return json.Marshal(resp)
	default:
		return nil, fmt.Errorf("unexpected message %s", msg.Kind())
	}
}

func (h *fakeHost) answer(got protocol.Request) (json.RawMessage, error) {
	switch got.Method {
	case protocol.MethodDaemon:
		params, err := got.DecodeDaemon()
		if err != nil {
			return nil, err
		}
		switch params.Call.Method {
		case "status", "ping":
			return json.Marshal(map[string]any{"ok": true, "vault": "prod", "note": ""})
		case "check":
			return json.Marshal(map[string]any{"started": true})
		case "setNote":
			return json.Marshal(map[string]any{"ok": true})
		default:
			return nil, fmt.Errorf("unknown daemon method %s", params.Call.Method)
		}
	case protocol.MethodExport, protocol.MethodAskHost, protocol.MethodAddTool:
		return json.RawMessage(`{}`), nil
	case protocol.MethodStore:
		params, err := got.DecodeStore()
		if err != nil {
			return nil, err
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		switch params.Op {
		case protocol.StoreGet:
			return json.Marshal(map[string]string{"value": h.store[params.Key]})
		case protocol.StoreSet:
			value := ""
			if params.Value != nil {
				value = *params.Value
			}
			h.store[params.Key] = value
			return json.RawMessage(`{}`), nil
		case protocol.StoreDelete:
			delete(h.store, params.Key)
			return json.RawMessage(`{}`), nil
		default:
			return nil, fmt.Errorf("unknown store op %s", params.Op)
		}
	case "askSecret":
		return json.Marshal(map[string]string{"result": "delivered"})
	default:
		return nil, fmt.Errorf("unexpected request %s", got.Method)
	}
}
