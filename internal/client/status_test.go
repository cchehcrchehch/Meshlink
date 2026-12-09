package client

import (
	"net"
	"testing"
	"time"

	"meshlink/internal/signal"
)

func TestStatusSnapshotPathAndCounters(t *testing.T) {
	direct := &net.UDPAddr{IP: net.ParseIP("203.0.113.5"), Port: 5000}
	relay := &net.UDPAddr{IP: net.ParseIP("203.0.113.9"), Port: 5001}

	c := &Client{
		name:      "self",
		tunName:   "ml0",
		startedAt: time.Now(),
		selfVIP:   net.ParseIP("10.42.0.2").To4(),
		peers: map[uint64]*peerState{
			1: {
				info:       signal.PeerInfo{Name: "direct-peer"},
				vip:        net.ParseIP("10.42.0.3").To4(),
				directAddr: direct,
				lastDirect: time.Now(),
				rtt:        20 * time.Millisecond,
			},
			2: {
				info:       signal.PeerInfo{Name: "relayed-peer"},
				vip:        net.ParseIP("10.42.0.4").To4(),
				lastDirect: time.Time{},
			},
			3: {
				info:       signal.PeerInfo{Name: "relay-node"},
				vip:        net.ParseIP("10.42.0.5").To4(),
				isRelay:    true,
				directAddr: relay,
				lastDirect: time.Now(),
			},
		},
	}
	c.countUp(100)
	c.countDown(200)

	snap := c.statusSnapshot()
	if snap.Self.VIP != "10.42.0.2" {
		t.Errorf("self vip = %q", snap.Self.VIP)
	}
	if snap.Self.BytesUp != 100 || snap.Self.BytesDown != 200 {
		t.Errorf("counters = %d/%d", snap.Self.BytesUp, snap.Self.BytesDown)
	}

	paths := map[string]string{}
	for _, p := range snap.Peers {
		paths[p.Name] = p.Path
	}
	if paths["direct-peer"] != "direct" {
		t.Errorf("direct-peer path = %q", paths["direct-peer"])
	}
	if paths["relayed-peer"] != "relay:relay-node" {
		t.Errorf("relayed-peer path = %q", paths["relayed-peer"])
	}
	if paths["relay-node"] != "direct" {
		t.Errorf("relay-node path = %q", paths["relay-node"])
	}
}
