// Package buttplugsim is a minimal in-process Buttplug message spec v3
// server for -simulate-motion review builds. It advertises one simulated
// stroker and one simulated vibrator, accepts every command and never
// touches a radio. Nothing here is used outside simulation.
package buttplugsim

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// pingMillis is the advertised keepalive. A nonzero value exercises the same
// watchdog path as a configured Intiface Central.
const pingMillis = 1000

// vibratorIndex is the simulated vibrator's device index and its position in
// the advertised list.
const vibratorIndex = 1

// Server is one simulated Intiface Central endpoint on loopback.
type Server struct {
	serveDone chan struct{}
	closed    bool
	listener  net.Listener
	server    *http.Server
	mu        sync.Mutex
	conns     map[*websocket.Conn]struct{}
}

// Start listens on an ephemeral loopback port.
func Start() (*Server, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	sim := &Server{serveDone: make(chan struct{}), listener: listener, conns: map[*websocket.Conn]struct{}{}}
	sim.server = &http.Server{Handler: http.HandlerFunc(sim.serve), ReadHeaderTimeout: 5 * time.Second}
	go func() { defer close(sim.serveDone); _ = sim.server.Serve(listener) }()
	return sim, nil
}

// Address is the ws:// URL clients connect to.
func (s *Server) Address() string {
	return "ws://" + s.listener.Addr().String()
}

// Close stops the server and drops every client.
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	for conn := range s.conns {
		_ = conn.CloseNow()
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := s.server.Shutdown(ctx)
	<-s.serveDone
	return err
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = conn.CloseNow()
		return
	}
	s.conns[conn] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		_ = conn.CloseNow()
	}()
	for {
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		replies, err := respond(data)
		if err != nil {
			return
		}
		writeCtx, cancel := context.WithTimeout(r.Context(), time.Second)
		err = conn.Write(writeCtx, websocket.MessageText, replies)
		cancel()
		if err != nil {
			return
		}
	}
}

// respond answers one frame of client messages in order.
func respond(data []byte) ([]byte, error) {
	var envelopes []map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelopes); err != nil {
		return nil, err
	}
	var replies []map[string]any
	for _, envelope := range envelopes {
		for kind, raw := range envelope {
			var header struct {
				ID uint32 `json:"Id"`
			}
			if err := json.Unmarshal(raw, &header); err != nil {
				return nil, err
			}
			replies = append(replies, reply(kind, header.ID)...)
		}
	}
	if len(replies) == 0 {
		return nil, errors.New("empty Buttplug frame")
	}
	return json.Marshal(replies)
}

func reply(kind string, id uint32) []map[string]any {
	switch kind {
	case "RequestServerInfo":
		return []map[string]any{{"ServerInfo": map[string]any{"Id": id, "ServerName": "MagicHandy simulator", "MessageVersion": 3, "MaxPingTime": pingMillis}}}
	case "RequestDeviceList":
		return []map[string]any{{"DeviceList": map[string]any{"Id": id, "Devices": devices()}}}
	case "StartScanning":
		return []map[string]any{{"Ok": map[string]any{"Id": id}}, {"ScanningFinished": map[string]any{"Id": 0}}}
	default:
		return []map[string]any{{"Ok": map[string]any{"Id": id}}}
	}
}

func devices() []map[string]any {
	return []map[string]any{
		{
			"DeviceIndex": 0, "DeviceName": "Simulated Stroker", "DeviceMessageTimingGap": 0,
			"DeviceMessages": map[string]any{
				"LinearCmd":     []map[string]any{{"FeatureDescriptor": "Position", "ActuatorType": "Position", "StepCount": 1000}},
				"StopDeviceCmd": map[string]any{},
			},
		},
		{
			"DeviceIndex": vibratorIndex, "DeviceName": "Simulated Vibrator", "DeviceMessageTimingGap": 0,
			"DeviceMessages": map[string]any{
				"ScalarCmd": []map[string]any{
					{"FeatureDescriptor": "Internal motor", "ActuatorType": "Vibrate", "StepCount": 20},
					{"FeatureDescriptor": "External motor", "ActuatorType": "Vibrate", "StepCount": 20},
				},
				"StopDeviceCmd": map[string]any{},
			},
		},
	}
}

// NotifyVibratorRemoved simulates an unsolicited DeviceRemoved event on
// the current WebSocket. It leaves the client and the other output online.
func (s *Server) NotifyVibratorRemoved(ctx context.Context) error {
	return s.notify(ctx, map[string]any{"DeviceRemoved": map[string]any{"Id": 0, "DeviceIndex": vibratorIndex}})
}

// NotifyVibratorReturned simulates the same device reappearing, as a
// Bluetooth vibrator does after a brief drop.
func (s *Server) NotifyVibratorReturned(ctx context.Context) error {
	added := map[string]any{"Id": 0}
	for key, value := range devices()[vibratorIndex] {
		added[key] = value
	}
	return s.notify(ctx, map[string]any{"DeviceAdded": added})
}

func (s *Server) notify(ctx context.Context, event map[string]any) error {
	data, err := json.Marshal([]map[string]any{event})
	if err != nil {
		return err
	}
	s.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.mu.Unlock()
	if len(conns) == 0 {
		return errors.New("no simulated Intiface client")
	}
	for _, conn := range conns {
		if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
			return err
		}
	}
	return nil
}
