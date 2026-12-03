package networking

import (
	"time"

	"fraudgraph/internal/models"
)

type TCPEvent struct {
	At            time.Time `json:"at"`
	Kind          string    `json:"kind"`
	TransactionID string    `json:"transaction_id,omitempty"`
}

type TCPStats struct {
	Listening  bool       `json:"tcp_listening"`
	Port       int        `json:"tcp_port"`
	Messages   uint64     `json:"tcp_messages_received"`
	Accepted   uint64     `json:"tcp_accepted"`
	Rejected   uint64     `json:"tcp_rejected"`
	Duplicates uint64     `json:"tcp_duplicates"`
	Retries    uint64     `json:"tcp_retries"`
	Events     []TCPEvent `json:"tcp_events"`
}

const recentTCPEvents = 32

func (n *Network) observeTCP(kind, id string) {
	n.tcpMu.Lock()
	defer n.tcpMu.Unlock()
	stats := &n.tcpStats
	switch kind {
	case "accepted":
		stats.Accepted++
		stats.Messages++
	case "duplicate":
		stats.Duplicates++
		stats.Messages++
	case "rejected":
		stats.Rejected++
		stats.Messages++
	case "retry":
		stats.Retries++
		stats.Messages++
	}
	if !models.ValidID(id) {
		id = ""
	}
	event := TCPEvent{At: time.Now().UTC(), Kind: kind, TransactionID: id}
	if len(stats.Events) < recentTCPEvents {
		stats.Events = append(stats.Events, event)
		return
	}
	stats.Events[n.tcpNext] = event
	n.tcpNext = (n.tcpNext + 1) % recentTCPEvents
}

func (n *Network) snapshotTCP() TCPStats {
	n.tcpMu.Lock()
	defer n.tcpMu.Unlock()
	stats := n.tcpStats
	stats.Events = make([]TCPEvent, 0, len(n.tcpStats.Events))
	for offset := range n.tcpStats.Events {
		i := (n.tcpNext + len(n.tcpStats.Events) - 1 - offset) % len(n.tcpStats.Events)
		stats.Events = append(stats.Events, n.tcpStats.Events[i])
	}
	return stats
}
