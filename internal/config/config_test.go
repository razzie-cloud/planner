package config

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{"ORIGIN": "http://planner.localhost:8080", "ACCESS_GATEWAY_URL": "http://access-gateway:8080", "POSTGRES_URI": "postgres://planner:password@localhost/planner"}
}

func TestLoadOriginsAndFlags(t *testing.T) {
	values := validEnv()
	c, err := Load([]string{"--port", "9090", "--log-level", "debug"}, func(k string) string { return values[k] })
	if err != nil || c.Port != "9090" || c.LogLevel != "DEBUG" || c.Address() != ":9090" {
		t.Fatalf("flag precedence: %+v, %v", c, err)
	}
	for _, tc := range []struct{ key, value string }{
		{"ORIGIN", "http://planner.localhost/"}, {"ORIGIN", "http://user:pass@planner.localhost"},
		{"ORIGIN", "http://planner.localhost?"}, {"ORIGIN", "http://planner.localhost:70000"},
		{"ORIGIN", "http://planner.localhost#"},
		{"ORIGIN", "http://planner.localhost:"},
		{"ACCESS_GATEWAY_URL", ""}, {"SERVICE_PORT", "0"}, {"LOG_LEVEL", "trace"},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			env := validEnv()
			env[tc.key] = tc.value
			if _, err := Load(nil, func(k string) string { return env[k] }); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestCapacityConfiguration(t *testing.T) {
	values := validEnv()
	load := func(args ...string) (Config, error) {
		return Load(args, func(k string) string { return values[k] })
	}
	c, err := load()
	if err != nil || c.MaxBoards != 256 || c.MaxCardsPerBoard != 1024 {
		t.Fatalf("default limits: %+v, %v", c, err)
	}
	values["MAX_BOARDS"], values["MAX_CARDS_PER_BOARD"] = "300", "2048"
	c, err = load()
	if err != nil || c.MaxBoards != 300 || c.MaxCardsPerBoard != 2048 {
		t.Fatalf("environment limits: %+v, %v", c, err)
	}
	for _, key := range []string{"MAX_BOARDS", "MAX_CARDS_PER_BOARD"} {
		for _, invalid := range []string{"0", "-1", "1.5", "bad", "999999999999999999999"} {
			values[key] = invalid
			if _, err := load(); err == nil {
				t.Errorf("accepted %s=%s", key, invalid)
			}
		}
		values[key] = "10"
	}
	values["MAX_BOARDS"], values["MAX_CARDS_PER_BOARD"] = "invalid", "invalid"
	c, err = load("--max-boards=1", "--max-cards-per-board=2")
	if err != nil || c.MaxBoards != 1 || c.MaxCardsPerBoard != 2 {
		t.Fatalf("flags must override environment: %+v, %v", c, err)
	}
}

func TestDirectURIWinsAndPasswordFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte("secret@with:reserved\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := Config{PostgresURI: "postgres://planner:old@localhost/planner", PostgresURIFrom: "invalid", BrokerTokenFile: "does-not-exist", PasswordFile: path}
	got, err := c.DatabaseURI(t.Context())
	if err != nil || !strings.Contains(got, "secret%40with%3Areserved@") {
		t.Fatalf("direct database config: %q %v", got, err)
	}
}

func TestAuthenticatedDiscovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	token := "v1.planner.1." + strings.Repeat("A", 43)
	if err := os.WriteFile(path, []byte(token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("client") != "planner" || r.URL.Query().Get("token") != token {
			t.Error("missing scoped token")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte("postgres://planner:fixture@localhost/planner"))
	}))
	defer server.Close()
	c := Config{PostgresURIFrom: server.URL + "/v1/instances/postgres/planner/uri?client=planner", BrokerTokenFile: path}
	got, err := c.DatabaseURI(t.Context())
	if err != nil || got != "postgres://planner:fixture@localhost/planner" {
		t.Fatalf("discovery: %q %v", got, err)
	}
}
