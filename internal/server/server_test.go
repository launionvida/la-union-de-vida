package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateUserAndRegisterNode(t *testing.T) {
	s := NewServer()
	if _, err := s.CreateUser("admin"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	key, err := s.CreateAuthKey("admin")
	if err != nil {
		t.Fatalf("CreateAuthKey() error = %v", err)
	}

	node, err := s.RegisterNode(NodeRegistration{
		AuthKey:     key,
		NodeID:      "node-100",
		PublicKey:   "public-key-abc",
		Name:        "srv-prod",
		MachineType: "linux",
		LastSeen:    "2026-08-16T10:00:00Z",
		AllowedIPs:  []string{"10.0.0.2/32"},
	})
	if err != nil {
		t.Fatalf("RegisterNode() error = %v", err)
	}

	if node.NodeID != "node-100" {
		t.Fatalf("node id mismatch: got %q", node.NodeID)
	}

	if got := s.CountNodes(); got != 1 {
		t.Fatalf("expected 1 node, got %d", got)
	}
}

func TestGeneratedConfigIncludesPeerInfo(t *testing.T) {
	s := NewServer()

	_, _ = s.CreateUser("team")
	teamKey, _ := s.CreateAuthKey("team")
	_, _ = s.RegisterNode(NodeRegistration{
		AuthKey:     teamKey,
		NodeID:      "node-200",
		PublicKey:   "abc123",
		Name:        "client-1",
		MachineType: "windows",
		AllowedIPs:  []string{"10.0.0.3/32"},
	})

	_, _ = s.CreateUser("ops")
	opsKey, _ := s.CreateAuthKey("ops")
	_, _ = s.RegisterNode(NodeRegistration{
		AuthKey:     opsKey,
		NodeID:      "node-201",
		PublicKey:   "def456",
		Name:        "client-2",
		MachineType: "linux",
		AllowedIPs:  []string{"10.0.0.4/32"},
	})

	cfg, err := s.NodeConfig("node-200")
	if err != nil {
		t.Fatalf("NodeConfig() error = %v", err)
	}

	if cfg.PrivateKey == "" {
		t.Fatal("private key should be generated")
	}
	if len(cfg.Peers) == 0 {
		t.Fatal("expected at least one peer entry")
	}
}

func TestNodeRegistrationHTTPFlow(t *testing.T) {
	s := NewServer()
	api := NewAPI(s)

	body, _ := json.Marshal(map[string]string{"name": "ops"})
	req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewReader(body))
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create user status = %d; body = %s", res.Code, res.Body.String())
	}

	body, _ = json.Marshal(map[string]string{"user": "ops"})
	req = httptest.NewRequest(http.MethodPost, "/api/authkeys", bytes.NewReader(body))
	res = httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create auth key status = %d; body = %s", res.Code, res.Body.String())
	}

	var keyResp struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &keyResp); err != nil {
		t.Fatalf("decode auth key: %v", err)
	}
	if keyResp.Key == "" {
		t.Fatal("expected auth key to be present")
	}

	tok, err := s.CreateToken("ops")
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}

	payload := map[string]interface{}{
		"auth_key":     keyResp.Key,
		"node_id":      "node-10",
		"public_key":   "pub-10",
		"name":         "laptop-1",
		"machine_type": "linux",
		"allowed_ips":  []string{"10.0.0.10/32"},
	}
	body, _ = json.Marshal(payload)
	req = httptest.NewRequest(http.MethodPost, "/api/nodes/register", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	res = httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("register node status = %d; body = %s", res.Code, res.Body.String())
	}

	cfgReq := httptest.NewRequest(http.MethodGet, "/api/nodes/node-10/config", nil)
	cfgReq.Header.Set("Authorization", "Bearer "+tok)
	cfgRes := httptest.NewRecorder()
	api.ServeHTTP(cfgRes, cfgReq)
	if cfgRes.Code != http.StatusOK {
		t.Fatalf("config status = %d; body = %s", cfgRes.Code, cfgRes.Body.String())
	}
}

func TestWireGuardConfigIncludesPeers(t *testing.T) {
	s := NewServer()
	if _, err := s.CreateUser("ops"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	key, _ := s.CreateAuthKey("ops")
	_, _ = s.RegisterNode(NodeRegistration{
		AuthKey:     key,
		NodeID:      "node-a",
		PublicKey:   "pub-a",
		Name:        "office-laptop",
		MachineType: "linux",
		AllowedIPs:  []string{"10.0.0.2/32"},
	})
	_, _ = s.CreateUser("eng")
	engKey, _ := s.CreateAuthKey("eng")
	_, _ = s.RegisterNode(NodeRegistration{
		AuthKey:     engKey,
		NodeID:      "node-b",
		PublicKey:   "pub-b",
		Name:        "build-box",
		MachineType: "linux",
		AllowedIPs:  []string{"10.0.0.3/32"},
	})

	cfg, err := s.WireGuardConfig("node-a")
	if err != nil {
		t.Fatalf("WireGuardConfig() error = %v", err)
	}
	if !bytes.Contains([]byte(cfg), []byte("[Interface]")) {
		t.Fatal("expected WireGuard interface section")
	}
	if !bytes.Contains([]byte(cfg), []byte("[Peer]")) {
		t.Fatal("expected peer section in WireGuard config")
	}
}

func TestListUsersAndNodesHTTP(t *testing.T) {
	s := NewServer()
	if _, err := s.CreateUser("ops"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if _, err := s.CreateUser("eng"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	opsKey, err := s.CreateAuthKey("ops")
	if err != nil {
		t.Fatalf("CreateAuthKey() error = %v", err)
	}
	if _, err := s.RegisterNode(NodeRegistration{
		AuthKey:     opsKey,
		NodeID:      "node-list-1",
		PublicKey:   "pub-list-1",
		Name:        "laptop-1",
		MachineType: "linux",
		AllowedIPs:  []string{"10.0.0.10/32"},
	}); err != nil {
		t.Fatalf("RegisterNode() error = %v", err)
	}

	api := NewAPI(s)
	tok, err := s.CreateToken("ops")
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}

	usersReq := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	usersReq.Header.Set("Authorization", "Bearer "+tok)
	usersRes := httptest.NewRecorder()
	api.ServeHTTP(usersRes, usersReq)
	if usersRes.Code != http.StatusOK {
		t.Fatalf("GET /api/users status = %d; body = %s", usersRes.Code, usersRes.Body.String())
	}

	nodesReq := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	nodesReq.Header.Set("Authorization", "Bearer "+tok)
	nodesRes := httptest.NewRecorder()
	api.ServeHTTP(nodesRes, nodesReq)
	if nodesRes.Code != http.StatusOK {
		t.Fatalf("GET /api/nodes status = %d; body = %s", nodesRes.Code, nodesRes.Body.String())
	}

	var users []User
	if err := json.Unmarshal(usersRes.Body.Bytes(), &users); err != nil {
		t.Fatalf("decode users response: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}

	var nodes []NodeRegistration
	if err := json.Unmarshal(nodesRes.Body.Bytes(), &nodes); err != nil {
		t.Fatalf("decode nodes response: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}
}

func TestNewDemoServerCreatesTwoNodeMesh(t *testing.T) {
	s := NewDemoServer()
	if got := s.CountNodes(); got != 2 {
		t.Fatalf("expected 2 demo nodes, got %d", got)
	}

	cfgA, err := s.NodeConfig("node-alpha")
	if err != nil {
		t.Fatalf("NodeConfig(node-alpha) error = %v", err)
	}
	if len(cfgA.Peers) != 1 {
		t.Fatalf("expected node-alpha to see 1 peer, got %d", len(cfgA.Peers))
	}
	if cfgA.Peers[0].Name != "build-box" {
		t.Fatalf("expected node-alpha peer to be build-box, got %q", cfgA.Peers[0].Name)
	}

	wg, err := s.WireGuardConfig("node-alpha")
	if err != nil {
		t.Fatalf("WireGuardConfig(node-alpha) error = %v", err)
	}
	if !bytes.Contains([]byte(wg), []byte("AllowedIPs = 10.0.0.3/32")) {
		t.Fatalf("expected peer IP in WireGuard config, got: %s", wg)
	}
}

func TestWireGuardConfigHTTPRoute(t *testing.T) {
	s := NewDemoServer()
	api := NewAPI(s)
	tok, err := s.CreateToken("ops")
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/nodes/node-alpha/wg", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /api/nodes/node-alpha/wg status = %d; body = %s", res.Code, res.Body.String())
	}
	if !bytes.Contains(res.Body.Bytes(), []byte("[Interface]")) {
		t.Fatalf("expected WireGuard interface in response: %s", res.Body.String())
	}
	if !bytes.Contains(res.Body.Bytes(), []byte("[Peer]")) {
		t.Fatalf("expected peers in response: %s", res.Body.String())
	}
}

func TestCreateTokenAndACL(t *testing.T) {
	s := NewServer()
	if _, err := s.CreateUserWithGroups("ops", "ops"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}
	if _, err := s.CreateUserWithGroups("eng", "eng"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}

	tok, err := s.CreateToken("ops")
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}
	if tok == "" {
		t.Fatal("expected token to be generated")
	}

	acl, err := s.CreateACL("ops", "eng", "allow")
	if err != nil {
		t.Fatalf("CreateACL() error = %v", err)
	}
	if acl.Source != "ops" || acl.Destination != "eng" {
		t.Fatalf("ACL mismatch: %+v", acl)
	}

	if got := s.ListACLs(); len(got) != 1 {
		t.Fatalf("expected 1 ACL, got %d", len(got))
	}
}

func TestTokenAndACLHTTPRoutes(t *testing.T) {
	s := NewServer()
	api := NewAPI(s)

	if _, err := s.CreateUserWithGroups("ops", "ops"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}
	if _, err := s.CreateUserWithGroups("eng", "eng"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}

	body, _ := json.Marshal(map[string]string{"user": "ops"})
	req := httptest.NewRequest(http.MethodPost, "/api/tokens", bytes.NewReader(body))
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("POST /api/tokens status = %d; body = %s", res.Code, res.Body.String())
	}

	var tokenResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &tokenResp); err != nil {
		t.Fatalf("decode token response: %v", err)
	}
	if tokenResp.Token == "" {
		t.Fatal("expected token to be present")
	}

	aclBody, _ := json.Marshal(map[string]string{"source": "ops", "destination": "eng", "action": "allow"})
	req = httptest.NewRequest(http.MethodPost, "/api/acls", bytes.NewReader(aclBody))
	res = httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("POST /api/acls status = %d; body = %s", res.Code, res.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/acls", nil)
	listReq.Header.Set("Authorization", "Bearer "+tokenResp.Token)
	listRes := httptest.NewRecorder()
	api.ServeHTTP(listRes, listReq)
	if listRes.Code != http.StatusOK {
		t.Fatalf("GET /api/acls status = %d; body = %s", listRes.Code, listRes.Body.String())
	}
}

func TestProtectedEndpointRequiresBearerToken(t *testing.T) {
	s := NewServer()
	if _, err := s.CreateUserWithGroups("ops", "ops"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}
	api := NewAPI(s)

	req := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/nodes without token status = %d; body = %s", res.Code, res.Body.String())
	}

	tok, err := s.CreateToken("ops")
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res = httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /api/nodes with token status = %d; body = %s", res.Code, res.Body.String())
	}
}

func TestACLCheckDeniesUnknownFlow(t *testing.T) {
	s := NewServer()
	if _, err := s.CreateUserWithGroups("ops", "ops"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}
	if _, err := s.CreateUserWithGroups("eng", "eng"); err != nil {
		t.Fatalf("CreateUserWithGroups() error = %v", err)
	}
	if _, err := s.CreateACL("ops", "eng", "allow"); err != nil {
		t.Fatalf("CreateACL() error = %v", err)
	}
	if !s.AllowsTraffic("ops", "eng") {
		t.Fatal("expected allow rule to permit traffic")
	}
	if s.AllowsTraffic("eng", "ops") {
		t.Fatal("expected no implicit reverse allow rule without explicit ACL")
	}
}
