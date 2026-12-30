package main

import (
	"encoding/json"
	"errors"
	"net"
	"time"
)

// Kodi talks to KoroKodi over its JSON-RPC port.
type Kodi struct{ Addr string }

type message struct {
	ID     any             `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
	Params struct {
		Data struct {
			ID    int64  `json:"id"`
			Text  string `json:"text"`
			Known bool   `json:"known"`
		} `json:"data"`
	} `json:"params"`
}

// talk sends one request and reads until done says so.
func (k *Kodi) talk(method string, params any, limit time.Duration, done func(message) bool) error {
	c, err := net.DialTimeout("tcp", k.Addr, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(limit))
	if params == nil {
		params = struct{}{}
	}
	if err := json.NewEncoder(c).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}); err != nil {
		return err
	}
	for in := json.NewDecoder(c); ; {
		var m message
		if err := in.Decode(&m); err != nil {
			return err
		}
		if done(m) {
			return nil
		}
	}
}

func (k *Kodi) Call(method string, params, out any) error {
	var got message
	if err := k.talk(method, params, 2*time.Second, func(m message) bool { got = m; return m.ID != nil }); err != nil {
		return err
	}
	if got.Error != nil {
		return errors.New(string(got.Error))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(got.Result, out)
}

func (k *Kodi) Up() bool { return k.Call("JSONRPC.Ping", nil, nil) == nil }

func (k *Kodi) Playing() bool {
	var players []struct{ Type string }
	return k.Call("Player.GetActivePlayers", nil, &players) == nil && len(players) > 0
}

// Order hands over a sentence and waits for KoroKodi's answer. "" if there was none.
func (k *Kodi) Order(text string, limit time.Duration) (answer string, known bool) {
	id := time.Now().UnixMilli()
	_ = k.talk("JSONRPC.NotifyAll", map[string]any{"sender": "korokodi", "message": "order", "data": map[string]any{"id": id, "text": text}}, limit, func(m message) bool {
		if m.Method != "Other.answer" || m.Params.Data.ID != id {
			return false
		}
		answer, known = m.Params.Data.Text, m.Params.Data.Known
		return true
	})
	return
}
