package webrtc

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	pion "github.com/pion/webrtc/v4"
)

// SignalRequest matches POST /api/ui/webrtc/signal.
type SignalRequest struct {
	Action string `json:"action"` // "offer", "close"
	PeerID string `json:"peerId,omitempty"`
	SDP    string `json:"sdp,omitempty"`
	Type   string `json:"type,omitempty"`
}

// SignalResponse returns the server's SDP answer and peerId.
type SignalResponse struct {
	OK     bool   `json:"ok"`
	PeerID string `json:"peerId"`
	SDP    string `json:"sdp,omitempty"`
	Type   string `json:"type,omitempty"`
}

// MessageHandler processes incoming DataChannel JSON requests from a browser peer.
type MessageHandler func(peerID string, payload []byte, send func([]byte) error)

type peerEntry struct {
	id        string
	pc        *pion.PeerConnection
	createdAt time.Time
}

// Manager manages active WebRTC P2P DataChannel sessions for Remote Workbench.
type Manager struct {
	mu      sync.Mutex
	peers   map[string]*peerEntry
	handler MessageHandler
}

// NewManager creates a WebRTC P2P peer manager.
func NewManager(handler MessageHandler) *Manager {
	return &Manager{
		peers:   make(map[string]*peerEntry),
		handler: handler,
	}
}

func randomPeerID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "p2p_" + hex.EncodeToString(b)
}

// HandleOffer accepts a browser SDP offer, creates a Pion PeerConnection, gathers ICE, and returns an SDP answer.
func (m *Manager) HandleOffer(sdpStr string) (SignalResponse, error) {
	if sdpStr == "" {
		return SignalResponse{}, fmt.Errorf("missing SDP offer")
	}
	cfg := pion.Configuration{
		ICEServers: []pion.ICEServer{
			{URLs: []string{"stun:stun.l.google.com:19302"}},
		},
	}
	pc, err := pion.NewPeerConnection(cfg)
	if err != nil {
		return SignalResponse{}, err
	}
	peerID := randomPeerID()

	pc.OnDataChannel(func(dc *pion.DataChannel) {
		dc.OnMessage(func(msg pion.DataChannelMessage) {
			if m.handler != nil {
				m.handler(peerID, msg.Data, func(reply []byte) error {
					return dc.SendText(string(reply))
				})
			} else {
				ack, _ := json.Marshal(map[string]any{"type": "pong", "peerId": peerID})
				_ = dc.SendText(string(ack))
			}
		})
	})

	pc.OnConnectionStateChange(func(state pion.PeerConnectionState) {
		if state == pion.PeerConnectionStateFailed || state == pion.PeerConnectionStateClosed || state == pion.PeerConnectionStateDisconnected {
			m.ClosePeer(peerID)
		}
	})

	offer := pion.SessionDescription{
		Type: pion.SDPTypeOffer,
		SDP:  sdpStr,
	}
	if err := pc.SetRemoteDescription(offer); err != nil {
		_ = pc.Close()
		return SignalResponse{}, err
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		_ = pc.Close()
		return SignalResponse{}, err
	}
	gatherComplete := pion.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		_ = pc.Close()
		return SignalResponse{}, err
	}
	select {
	case <-gatherComplete:
	case <-time.After(3 * time.Second):
	}

	m.mu.Lock()
	m.peers[peerID] = &peerEntry{id: peerID, pc: pc, createdAt: time.Now()}
	m.mu.Unlock()

	local := pc.LocalDescription()
	return SignalResponse{
		OK:     true,
		PeerID: peerID,
		SDP:    local.SDP,
		Type:   local.Type.String(),
	}, nil
}

// ClosePeer closes and removes a PeerConnection by ID.
func (m *Manager) ClosePeer(peerID string) {
	m.mu.Lock()
	entry, ok := m.peers[peerID]
	delete(m.peers, peerID)
	m.mu.Unlock()
	if ok && entry.pc != nil {
		_ = entry.pc.Close()
	}
}
