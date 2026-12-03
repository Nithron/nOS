package alerts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// A channel's secrets never leave the engine, and reading a channel
// changes nothing (pre-v1 found 143).
func TestChannelSecretsAreWriteOnly(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(zerolog.Nop(), dir, nil, nil)
	ch := &NotificationChannel{Name: "mail", Type: "email", Enabled: true, Config: map[string]interface{}{
		"smtp_host": "mail.example.com", "smtp_port": 587, "smtp_user": "nas", "smtp_password": "hunter2",
		"from": "nas@example.com", "to": []interface{}{"alex@example.com"},
	}}
	if err := e.CreateChannel(ch); err != nil {
		t.Fatal(err)
	}
	id := ch.ID
	stored := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "channels.json"))
		return string(b)
	}
	shown := func(c *NotificationChannel) string { b, _ := json.Marshal(c); return string(b) }

	if strings.Contains(shown(ch), "hunter2") {
		t.Fatalf("the create answer shows the password: %s", shown(ch))
	}
	for _, c := range e.ListChannels() {
		if strings.Contains(shown(c), "hunter2") {
			t.Fatalf("the list shows the password: %s", shown(c))
		}
	}
	for i := 0; i < 2; i++ {
		c, err := e.GetChannel(id)
		if err != nil || strings.Contains(shown(c), "hunter2") || c.Config["smtp_password"] != "***" {
			t.Fatalf("get %d: %v %s", i, err, shown(c))
		}
	}
	// Reading it twice left the password as it was, here and on disk.
	_ = e.UpdateChannel(id, &NotificationChannel{Name: "mail", Type: "email", Enabled: true, Config: map[string]interface{}{
		"smtp_host": "mail.example.com", "smtp_port": 587, "smtp_user": "nas", "smtp_password": "***",
		"from": "nas@example.com", "to": []interface{}{"alex@example.com"},
	}})
	if !strings.Contains(stored(), `"hunter2"`) {
		t.Fatalf("the password was lost: %s", stored())
	}
	// A new value replaces it.
	_ = e.UpdateChannel(id, &NotificationChannel{Name: "mail", Type: "email", Enabled: true, Config: map[string]interface{}{
		"smtp_host": "mail.example.com", "smtp_password": "correct-horse",
	}})
	if s := stored(); !strings.Contains(s, `"correct-horse"`) || strings.Contains(s, "hunter2") {
		t.Fatalf("the new password: %s", s)
	}
}

func TestWebhookHeadersAreWriteOnly(t *testing.T) {
	e := NewEngine(zerolog.Nop(), t.TempDir(), nil, nil)
	ch := &NotificationChannel{Name: "hook", Type: "webhook", Enabled: true, Config: map[string]interface{}{
		"url": "https://hooks.example.com/nas", "secret": "s1",
		"headers": map[string]interface{}{"Authorization": "Bearer tok"},
	}}
	if err := e.CreateChannel(ch); err != nil {
		t.Fatal(err)
	}
	c, _ := e.GetChannel(ch.ID)
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), "tok") || strings.Contains(string(b), `"s1"`) {
		t.Fatalf("shown: %s", b)
	}
	_ = e.UpdateChannel(ch.ID, &NotificationChannel{Name: "hook", Type: "webhook", Enabled: true, Config: map[string]interface{}{
		"url": "https://hooks.example.com/nas2", "secret": "***",
		"headers": map[string]interface{}{"Authorization": "***"},
	}})
	e.mu.RLock()
	live := e.channels[ch.ID]
	e.mu.RUnlock()
	if live.Config["secret"] != "s1" || live.Config["headers"].(map[string]interface{})["Authorization"] != "Bearer tok" {
		t.Fatalf("kept: %v", live.Config)
	}
}

// A test with the form's values: a masked secret is the saved one.
func TestTestChannelConfig(t *testing.T) {
	e := NewEngine(zerolog.Nop(), t.TempDir(), nil, nil)
	var got *NotificationChannel
	e.send = func(ch *NotificationChannel, _ NotificationMessage) error { got = ch; return nil }
	ch := &NotificationChannel{Name: "hook", Type: "webhook", Enabled: true, Config: map[string]interface{}{"url": "https://a.example/x", "secret": "s1"}}
	if err := e.CreateChannel(ch); err != nil {
		t.Fatal(err)
	}
	form := &NotificationChannel{ID: ch.ID, Type: "webhook", Config: map[string]interface{}{"url": "https://b.example/y", "secret": "***"}}
	if err := e.TestChannelConfig(form); err != nil || got.Config["secret"] != "s1" || got.Config["url"] != "https://b.example/y" {
		t.Fatalf("%v %+v", err, got)
	}
	if e.TestChannelConfig(&NotificationChannel{Type: "sms"}) == nil {
		t.Fatal("an unknown type")
	}
	if c, _ := e.GetChannel(ch.ID); c.Config["url"] != "https://a.example/x" {
		t.Fatal("a test changed the saved channel")
	}
}

func TestChannelSecretRemoved(t *testing.T) {
	e := NewEngine(zerolog.Nop(), t.TempDir(), nil, nil)
	ch := &NotificationChannel{Name: "n", Type: "ntfy", Enabled: true, Config: map[string]interface{}{"server_url": "https://ntfy.example.com", "topic": "t", "token": "tk"}}
	if err := e.CreateChannel(ch); err != nil {
		t.Fatal(err)
	}
	_ = e.UpdateChannel(ch.ID, &NotificationChannel{Name: "n", Type: "ntfy", Enabled: true, Config: map[string]interface{}{"server_url": "https://ntfy.example.com", "topic": "t"}})
	e.mu.RLock()
	kept := e.channels[ch.ID].Config["token"]
	e.mu.RUnlock()
	if kept != "tk" {
		t.Fatalf("left out: %v", kept)
	}
	_ = e.UpdateChannel(ch.ID, &NotificationChannel{Name: "n", Type: "ntfy", Enabled: true, Config: map[string]interface{}{"server_url": "https://ntfy.example.com", "topic": "t", "token": ""}})
	e.mu.RLock()
	_, still := e.channels[ch.ID].Config["token"]
	e.mu.RUnlock()
	if still {
		t.Fatal("an empty token didn't remove it")
	}
}
