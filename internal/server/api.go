package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type API struct {
	server *Server
}

func NewAPI(s *Server) *API {
	return &API{server: s}
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.WriteHeader(http.StatusOK)
		return
	}

	if !a.isAuthorized(r) {
		if r.URL.Path == "/api/users" && r.Method == http.MethodPost {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/authkeys" && r.Method == http.MethodPost {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/tokens" && r.Method == http.MethodPost {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/acls" && r.Method == http.MethodPost {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/nodes/register" && r.Method == http.MethodPost {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/health":
		a.handleHealth(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/metrics":
		a.handleMetrics(w, r)
    
	case r.Method == http.MethodGet && r.URL.Path == "/api/users":
		a.handleListUsers(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/users":
		a.handleCreateUser(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/authkeys":
		a.handleListAuthKeys(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/authkeys":
		a.handleCreateAuthKey(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/tokens":
		a.handleCreateToken(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/acls":
		a.handleListACLs(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/acls":
		a.handleCreateACL(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/nodes":
		a.handleListNodes(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/nodes/register":
		a.handleRegisterNode(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/nodes/") && strings.HasSuffix(r.URL.Path, "/config"):
		a.handleNodeConfig(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/nodes/") && strings.HasSuffix(r.URL.Path, "/wg"):
		a.handleWireGuardConfig(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": "ok", "nodes": a.server.CountNodes()})
}

func (a *API) handleMetrics(w http.ResponseWriter, r *http.Request) {
	// Very small metrics endpoint for demos
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	nodes := a.server.CountNodes()
	_, _ = w.Write([]byte(fmt.Sprintf("vpn_nodes %d\n", nodes)))
}

func (a *API) isAuthorized(r *http.Request) bool {
	if r.URL.Path == "/api/users" && (r.Method == http.MethodPost || r.Method == http.MethodGet) {
		return true
	}
	if r.URL.Path == "/api/authkeys" && r.Method == http.MethodPost {
		return true
	}
	if r.URL.Path == "/api/tokens" && r.Method == http.MethodPost {
		return true
	}
	if r.URL.Path == "/api/acls" && r.Method == http.MethodPost {
		return true
	}
	if r.URL.Path == "/api/nodes/register" && r.Method == http.MethodPost {
		return true
	}

	auth := r.Header.Get("Authorization")
	if auth == "" {
		return false
	}
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return false
	}
	_, ok := a.server.ValidateBearerToken(parts[1])
	return ok
}

func (a *API) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users := a.server.ListUsers()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(users)
}

func (a *API) handleListAuthKeys(w http.ResponseWriter, r *http.Request) {
	keys := make([]AuthKey, 0, len(a.server.authKeys))
	for _, key := range a.server.authKeys {
		keys = append(keys, key)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(keys)
}

func (a *API) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes := a.server.ListNodes()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(nodes)
}

func (a *API) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	user, err := a.server.CreateUser(payload.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(user)
}

func (a *API) handleCreateAuthKey(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		User string `json:"user"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	key, err := a.server.CreateAuthKey(payload.User)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"key": key})
}

func (a *API) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		User string `json:"user"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	tok, err := a.server.CreateToken(payload.User)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"token": tok})
}

func (a *API) handleListACLs(w http.ResponseWriter, r *http.Request) {
	acls := a.server.ListACLs()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(acls)
}

func (a *API) handleCreateACL(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Source      string `json:"source"`
		Destination string `json:"destination"`
		Action      string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	acl, err := a.server.CreateACL(payload.Source, payload.Destination, payload.Action)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(acl)
}

func (a *API) handleRegisterNode(w http.ResponseWriter, r *http.Request) {
	var payload NodeRegistration
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	registeredNode, err := a.server.RegisterNode(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(registeredNode)
}

func (a *API) handleNodeConfig(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "api" || parts[1] != "nodes" || parts[3] != "config" {
		http.NotFound(w, r)
		return
	}
	nodeID := parts[2]
	cfg, err := a.server.NodeConfig(nodeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (a *API) handleWireGuardConfig(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "api" || parts[1] != "nodes" || parts[3] != "wg" {
		http.NotFound(w, r)
		return
	}
	cfg, err := a.server.WireGuardConfig(parts[2])
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(cfg))
}
