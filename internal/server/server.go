package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

type User struct {
	Name   string   `json:"name"`
	Groups []string `json:"groups,omitempty"`
}

type AuthKey struct {
	Key  string `json:"key"`
	User string `json:"user"`
	Used bool   `json:"used"`
}

type Token struct {
	Token string `json:"token"`
	User  string `json:"user"`
	Used  bool   `json:"used"`
}

type ACL struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Action      string `json:"action"`
}

type NodeRegistration struct {
	AuthKey     string   `json:"auth_key"`
	NodeID      string   `json:"node_id"`
	PublicKey   string   `json:"public_key"`
	Name        string   `json:"name"`
	MachineType string   `json:"machine_type"`
	LastSeen    string   `json:"last_seen,omitempty"`
	AllowedIPs  []string `json:"allowed_ips"`
}

type Peer struct {
	PublicKey  string   `json:"public_key"`
	AllowedIPs []string `json:"allowed_ips"`
	Endpoint   string   `json:"endpoint"`
	Name       string   `json:"name"`
}

type NodeConfig struct {
	PrivateKey string `json:"private_key"`
	ListenPort int    `json:"listen_port"`
	Peers      []Peer `json:"peers"`
}

type serverState struct {
	Users    map[string]User             `json:"users"`
	AuthKeys map[string]AuthKey          `json:"auth_keys"`
	Nodes    map[string]NodeRegistration `json:"nodes"`
	Tokens   map[string]Token            `json:"tokens"`
	ACLs     []ACL                       `json:"acls"`
}

type Server struct {
	mu          sync.Mutex
	storagePath string
	db          *sql.DB
	users       map[string]User
	authKeys    map[string]AuthKey
	nodes       map[string]NodeRegistration
	configs     map[string]NodeConfig
	tokens      map[string]Token
	acls        []ACL
}

func NewServer() *Server {
	return NewServerWithDB("")
}

func NewServerWithDB(path string) *Server {
	s := &Server{
		storagePath: path,
		users:       make(map[string]User),
		authKeys:    make(map[string]AuthKey),
		nodes:       make(map[string]NodeRegistration),
		configs:     make(map[string]NodeConfig),
		tokens:      make(map[string]Token),
		acls:        make([]ACL, 0),
	}
	if err := s.loadState(); err != nil {
		panic(err)
	}
	return s
}

func (s *Server) ensureDatabase() error {
	if s.storagePath == "" || s.storagePath == ":memory:" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.storagePath), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", s.storagePath)
	if err != nil {
		return err
	}
	s.db = db

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			name TEXT PRIMARY KEY,
			groups TEXT
		);
		CREATE TABLE IF NOT EXISTS auth_keys (
			key TEXT PRIMARY KEY,
			user_name TEXT,
			used INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS nodes (
			node_id TEXT PRIMARY KEY,
			auth_key TEXT,
			public_key TEXT,
			name TEXT,
			machine_type TEXT,
			last_seen TEXT,
			allowed_ips TEXT
		);
		CREATE TABLE IF NOT EXISTS tokens (
			token TEXT PRIMARY KEY,
			user_name TEXT,
			used INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS acls (
			source_user TEXT,
			destination_user TEXT,
			action TEXT
		);
	`); err != nil {
		_ = db.Close()
		return err
	}
	return nil
}

func (s *Server) loadState() error {
	if s.storagePath == "" || s.storagePath == ":memory:" {
		return nil
	}
	if err := s.ensureDatabase(); err != nil {
		return err
	}

	// If SQLite DB is available, load data from tables.
	if s.db != nil {
		users := make(map[string]User)
		rows, err := s.db.Query("SELECT name, groups FROM users")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var groupsText sql.NullString
			if err := rows.Scan(&name, &groupsText); err != nil {
				return err
			}
			var groups []string
			if groupsText.Valid && groupsText.String != "" {
				_ = json.Unmarshal([]byte(groupsText.String), &groups)
			}
			users[name] = User{Name: name, Groups: groups}
		}

		authKeys := make(map[string]AuthKey)
		rows2, err := s.db.Query("SELECT key, user_name, used FROM auth_keys")
		if err != nil {
			return err
		}
		defer rows2.Close()
		for rows2.Next() {
			var key, userName string
			var usedInt int
			if err := rows2.Scan(&key, &userName, &usedInt); err != nil {
				return err
			}
			authKeys[key] = AuthKey{Key: key, User: userName, Used: usedInt != 0}
		}

		nodes := make(map[string]NodeRegistration)
		rows3, err := s.db.Query("SELECT node_id, auth_key, public_key, name, machine_type, last_seen, allowed_ips FROM nodes")
		if err != nil {
			return err
		}
		defer rows3.Close()
		for rows3.Next() {
			var nodeID, authKey, publicKey, name, machineType, lastSeen string
			var allowedText sql.NullString
			if err := rows3.Scan(&nodeID, &authKey, &publicKey, &name, &machineType, &lastSeen, &allowedText); err != nil {
				return err
			}
			var allowed []string
			if allowedText.Valid && allowedText.String != "" {
				_ = json.Unmarshal([]byte(allowedText.String), &allowed)
			}
			nodes[nodeID] = NodeRegistration{
				AuthKey:     authKey,
				NodeID:      nodeID,
				PublicKey:   publicKey,
				Name:        name,
				MachineType: machineType,
				LastSeen:    lastSeen,
				AllowedIPs:  allowed,
			}
		}

		tokens := make(map[string]Token)
		rows4, err := s.db.Query("SELECT token, user_name, used FROM tokens")
		if err != nil {
			return err
		}
		defer rows4.Close()
		for rows4.Next() {
			var tokenText, userName string
			var usedInt int
			if err := rows4.Scan(&tokenText, &userName, &usedInt); err != nil {
				return err
			}
			tokens[tokenText] = Token{Token: tokenText, User: userName, Used: usedInt != 0}
		}

		acls := make([]ACL, 0)
		rows5, err := s.db.Query("SELECT source_user, destination_user, action FROM acls")
		if err != nil {
			return err
		}
		defer rows5.Close()
		for rows5.Next() {
			var src, dst, action string
			if err := rows5.Scan(&src, &dst, &action); err != nil {
				return err
			}
			acls = append(acls, ACL{Source: src, Destination: dst, Action: action})
		}

		s.users = users
		s.authKeys = authKeys
		s.nodes = nodes
		s.tokens = tokens
		s.acls = acls
		s.rebuildConfigs()
		return nil
	}

	// Fallback: previous JSON-file based persistence
	if _, err := os.Stat(s.storagePath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	data, err := os.ReadFile(s.storagePath)
	if err != nil {
		return err
	}
	state := serverState{Users: make(map[string]User), AuthKeys: make(map[string]AuthKey), Nodes: make(map[string]NodeRegistration), Tokens: make(map[string]Token)}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &state); err != nil {
			return err
		}
	}
	if state.Users != nil {
		s.users = state.Users
	} else {
		s.users = make(map[string]User)
	}
	if state.AuthKeys != nil {
		s.authKeys = state.AuthKeys
	} else {
		s.authKeys = make(map[string]AuthKey)
	}
	if state.Nodes != nil {
		s.nodes = state.Nodes
	} else {
		s.nodes = make(map[string]NodeRegistration)
	}
	if state.Tokens != nil {
		s.tokens = state.Tokens
	} else {
		s.tokens = make(map[string]Token)
	}
	s.acls = state.ACLs
	s.rebuildConfigs()
	return nil
}

func (s *Server) persistState() error {
	if s.storagePath == "" || s.storagePath == ":memory:" {
		return nil
	}
	// If using SQLite DB, persist into DB tables instead of JSON file.
	if s.db != nil {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		// Clear tables
		if _, err := tx.Exec("DELETE FROM users"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM auth_keys"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM nodes"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM tokens"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM acls"); err != nil {
			return err
		}

		// Insert users
		for name, u := range s.users {
			groupsB, _ := json.Marshal(u.Groups)
			if _, err := tx.Exec("INSERT INTO users(name, groups) VALUES (?, ?)", name, string(groupsB)); err != nil {
				return err
			}
		}
		// Insert auth keys
		for k, ak := range s.authKeys {
			used := 0
			if ak.Used {
				used = 1
			}
			if _, err := tx.Exec("INSERT INTO auth_keys(key, user_name, used) VALUES (?, ?, ?)", k, ak.User, used); err != nil {
				return err
			}
		}
		// Insert nodes
		for id, n := range s.nodes {
			allowedB, _ := json.Marshal(n.AllowedIPs)
			if _, err := tx.Exec("INSERT INTO nodes(node_id, auth_key, public_key, name, machine_type, last_seen, allowed_ips) VALUES (?, ?, ?, ?, ?, ?, ?)", id, n.AuthKey, n.PublicKey, n.Name, n.MachineType, n.LastSeen, string(allowedB)); err != nil {
				return err
			}
		}
		// Insert tokens
		for tkn, t := range s.tokens {
			used := 0
			if t.Used {
				used = 1
			}
			if _, err := tx.Exec("INSERT INTO tokens(token, user_name, used) VALUES (?, ?, ?)", tkn, t.User, used); err != nil {
				return err
			}
		}
		// Insert acls
		for _, a := range s.acls {
			if _, err := tx.Exec("INSERT INTO acls(source_user, destination_user, action) VALUES (?, ?, ?)", a.Source, a.Destination, a.Action); err != nil {
				return err
			}
		}

		return tx.Commit()
	}

	if err := os.MkdirAll(filepath.Dir(s.storagePath), 0o755); err != nil {
		return err
	}
	payload := serverState{
		Users:    s.users,
		AuthKeys: s.authKeys,
		Nodes:    s.nodes,
		Tokens:   s.tokens,
		ACLs:     s.acls,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.storagePath, data, 0o644)
}

func (s *Server) CreateUser(name string) (User, error) {
	return s.CreateUserWithGroups(name)
}

func (s *Server) CreateUserWithGroups(name string, groups ...string) (User, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return User{}, errors.New("user name cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[name]; ok {
		return User{}, fmt.Errorf("user %q already exists", name)
	}
	cleanGroups := make([]string, 0, len(groups))
	seen := map[string]struct{}{}
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if _, ok := seen[g]; ok {
			continue
		}
		seen[g] = struct{}{}
		cleanGroups = append(cleanGroups, g)
	}
	u := User{Name: name, Groups: cleanGroups}
	s.users[name] = u
	if err := s.persistState(); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Server) CreateAuthKey(user string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[user]; !ok {
		return "", fmt.Errorf("user %q not found", user)
	}
	key := strings.ToUpper(randomToken(16))
	s.authKeys[key] = AuthKey{Key: key, User: user}
	if err := s.persistState(); err != nil {
		return "", err
	}
	return key, nil
}

func (s *Server) RegisterNode(r NodeRegistration) (NodeRegistration, error) {
	if r.AuthKey == "" {
		return NodeRegistration{}, errors.New("auth key is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.authKeys[r.AuthKey]
	if !ok {
		return NodeRegistration{}, errors.New("invalid auth key")
	}
	if key.Used {
		return NodeRegistration{}, errors.New("auth key already used")
	}
	if r.NodeID == "" {
		return NodeRegistration{}, errors.New("node id is required")
	}
	if _, exists := s.nodes[r.NodeID]; exists {
		return NodeRegistration{}, fmt.Errorf("node %q already registered", r.NodeID)
	}
	key.Used = true
	s.authKeys[r.AuthKey] = key
	s.nodes[r.NodeID] = r
	s.rebuildConfigs()
	if err := s.persistState(); err != nil {
		return NodeRegistration{}, err
	}
	return r, nil
}

func (s *Server) ListUsers() []User {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.users))
	for name := range s.users {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	out := make([]User, 0, len(keys))
	for _, name := range keys {
		out = append(out, s.users[name])
	}
	return out
}

func (s *Server) ListNodes() []NodeRegistration {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.nodes))
	for nodeID := range s.nodes {
		keys = append(keys, nodeID)
	}
	sort.Strings(keys)
	out := make([]NodeRegistration, 0, len(keys))
	for _, nodeID := range keys {
		out = append(out, s.nodes[nodeID])
	}
	return out
}

func (s *Server) CreateToken(user string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[user]; !ok {
		return "", fmt.Errorf("user %q not found", user)
	}
	tok := strings.ToUpper(randomToken(24))
	s.tokens[tok] = Token{Token: tok, User: user}
	if err := s.persistState(); err != nil {
		return "", err
	}
	return tok, nil
}

func (s *Server) CreateACL(source, destination, action string) (ACL, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	source = strings.TrimSpace(source)
	destination = strings.TrimSpace(destination)
	action = strings.TrimSpace(action)
	if source == "" || destination == "" {
		return ACL{}, errors.New("source and destination are required")
	}
	if _, ok := s.users[source]; !ok {
		return ACL{}, fmt.Errorf("source user %q not found", source)
	}
	if _, ok := s.users[destination]; !ok {
		return ACL{}, fmt.Errorf("destination user %q not found", destination)
	}
	if action == "" {
		action = "allow"
	}
	acl := ACL{Source: source, Destination: destination, Action: strings.ToLower(action)}
	s.acls = append(s.acls, acl)
	if err := s.persistState(); err != nil {
		return ACL{}, err
	}
	return acl, nil
}

func (s *Server) ListACLs() []ACL {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ACL, len(s.acls))
	copy(out, s.acls)
	return out
}

func (s *Server) AllowsTraffic(source, destination string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, acl := range s.acls {
		if acl.Source == source && acl.Destination == destination && strings.EqualFold(acl.Action, "allow") {
			return true
		}
	}
	return false
}

func (s *Server) ValidateBearerToken(token string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, ok := s.tokens[token]
	if !ok || tok.Used {
		return "", false
	}
	return tok.User, true
}

func NewDemoServer() *Server {
	s := NewServer()

	for _, name := range []string{"ops", "eng"} {
		if _, err := s.CreateUser(name); err != nil && !strings.Contains(err.Error(), "already exists") {
			panic(err)
		}
	}

	for _, item := range []struct {
		user      string
		nodeID    string
		publicKey string
		name      string
		allowedIP string
	}{
		{user: "ops", nodeID: "node-alpha", publicKey: "pub-alpha", name: "office-laptop", allowedIP: "10.0.0.2/32"},
		{user: "eng", nodeID: "node-beta", publicKey: "pub-beta", name: "build-box", allowedIP: "10.0.0.3/32"},
	} {
		key, err := s.CreateAuthKey(item.user)
		if err != nil && !strings.Contains(err.Error(), "already exists") {
			panic(err)
		}
		if key == "" {
			key, _ = s.CreateAuthKey(item.user)
		}
		if _, err := s.RegisterNode(NodeRegistration{
			AuthKey:     key,
			NodeID:      item.nodeID,
			PublicKey:   item.publicKey,
			Name:        item.name,
			MachineType: "linux",
			AllowedIPs:  []string{item.allowedIP},
		}); err != nil && !strings.Contains(err.Error(), "already registered") && !strings.Contains(err.Error(), "already used") {
			panic(err)
		}
	}
	return s
}

func (s *Server) CountNodes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.nodes)
}

func (s *Server) NodeConfig(nodeID string) (NodeConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, ok := s.configs[nodeID]
	if !ok {
		return NodeConfig{}, fmt.Errorf("node %q not found", nodeID)
	}
	if cfg.PrivateKey == "" {
		cfg.PrivateKey = randomToken(32)
	}
	return cfg, nil
}

func (s *Server) WireGuardConfig(nodeID string) (string, error) {
	cfg, err := s.NodeConfig(nodeID)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("[Interface]\n")
	b.WriteString(fmt.Sprintf("PrivateKey = %s\n", cfg.PrivateKey))
	b.WriteString("Address = 10.0.0.0/24\n")
	b.WriteString("ListenPort = 41641\n\n")
	for _, peer := range cfg.Peers {
		b.WriteString("[Peer]\n")
		b.WriteString(fmt.Sprintf("PublicKey = %s\n", peer.PublicKey))
		b.WriteString("Endpoint = vpn.example.com:41641\n")
		b.WriteString("AllowedIPs = ")
		for i, ip := range peer.AllowedIPs {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(ip)
		}
		b.WriteString("\n")
		b.WriteString("PersistentKeepalive = 25\n\n")
	}
	return b.String(), nil
}

func (s *Server) rebuildConfigs() {
	for nodeID := range s.nodes {
		cfg := NodeConfig{PrivateKey: randomToken(32), ListenPort: 41641}
		for peerID, peer := range s.nodes {
			if peerID == nodeID {
				continue
			}
			cfg.Peers = append(cfg.Peers, Peer{
				PublicKey:  peer.PublicKey,
				AllowedIPs: peer.AllowedIPs,
				Endpoint:   "vpn.example.com:41641",
				Name:       peer.Name,
			})
		}
		s.configs[nodeID] = cfg
	}
}

func randomToken(length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = alphabet[rand.Intn(len(alphabet))]
	}
	return string(b)
}
