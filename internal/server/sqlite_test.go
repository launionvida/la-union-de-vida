package server

import (
	"os"
	"testing"
)

func TestServerPersistsAcrossInstances(t *testing.T) {
	dbPath := "vpn-test.db"
	defer func() { _ = os.Remove(dbPath) }()

	first := NewServerWithDB(dbPath)
	if _, err := first.CreateUser("ops"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	key, err := first.CreateAuthKey("ops")
	if err != nil {
		t.Fatalf("CreateAuthKey() error = %v", err)
	}
	if _, err := first.RegisterNode(NodeRegistration{
		AuthKey:     key,
		NodeID:      "node-persist",
		PublicKey:   "pub-persist",
		Name:        "persisted-node",
		MachineType: "linux",
		AllowedIPs:  []string{"10.0.0.30/32"},
	}); err != nil {
		t.Fatalf("RegisterNode() error = %v", err)
	}

	second := NewServerWithDB(dbPath)
	if got := second.CountNodes(); got != 1 {
		t.Fatalf("expected persisted node count = 1, got %d", got)
	}
	if _, err := second.NodeConfig("node-persist"); err != nil {
		t.Fatalf("NodeConfig() after reload error = %v", err)
	}
}
