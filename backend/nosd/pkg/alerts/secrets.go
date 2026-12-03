package alerts

// A channel's secrets are write-only (pre-v1 found 143): the API shows
// "***" for one that is set, and an update that sends "***" or nothing
// keeps it. Nothing outside the engine gets its live channels.

// Masked is what the API shows for a secret that is set.
const Masked = "***"

// secretKeys are the config values of each channel type that are secrets.
var secretKeys = map[string][]string{
	"email":   {"smtp_password"},
	"webhook": {"secret"},
	"ntfy":    {"password", "token"},
}

// copyChannel is a deep enough copy: its own Config and webhook headers.
func copyChannel(ch *NotificationChannel) *NotificationChannel {
	c := *ch
	c.Config = make(map[string]interface{}, len(ch.Config))
	for k, v := range ch.Config {
		if h, ok := v.(map[string]interface{}); ok {
			hc := make(map[string]interface{}, len(h))
			for hk, hv := range h {
				hc[hk] = hv
			}
			v = hc
		}
		c.Config[k] = v
	}
	if ch.QuietHours != nil {
		q := *ch.QuietHours
		c.QuietHours = &q
	}
	return &c
}

func isSet(v interface{}) bool {
	s, ok := v.(string)
	return ok && s != ""
}

// redacted is ch as the API shows it: each secret that is set, and every
// webhook header's value (they carry tokens), as Masked.
func redacted(ch *NotificationChannel) *NotificationChannel {
	c := copyChannel(ch)
	for _, k := range secretKeys[c.Type] {
		if isSet(c.Config[k]) {
			c.Config[k] = Masked
		}
	}
	if h, ok := c.Config["headers"].(map[string]interface{}); ok && c.Type == "webhook" {
		for hk, hv := range h {
			if isSet(hv) {
				h[hk] = Masked
			}
		}
	}
	return c
}

// keepSecrets gives update the existing secrets it sent back as Masked or
// left out; an empty one removes it. A webhook header sent as Masked keeps
// its value; one left out is gone.
func keepSecrets(existing, update *NotificationChannel) {
	if update.Config == nil {
		update.Config = map[string]interface{}{}
	}
	if existing.Type != update.Type {
		return
	}
	for _, k := range secretKeys[update.Type] {
		raw, sent := update.Config[k]
		v, _ := raw.(string)
		switch {
		case !sent || v == Masked: // left out or untouched: kept
			if old, ok := existing.Config[k]; ok {
				update.Config[k] = old
			} else {
				delete(update.Config, k)
			}
		case v == "": // removed (F-11's form)
			delete(update.Config, k)
		}
	}
	nh, ok1 := update.Config["headers"].(map[string]interface{})
	oh, ok2 := existing.Config["headers"].(map[string]interface{})
	if ok1 && ok2 {
		for hk, hv := range nh {
			if s, _ := hv.(string); s == Masked {
				if old, ok := oh[hk]; ok {
					nh[hk] = old
				} else {
					delete(nh, hk)
				}
			}
		}
	}
}

// TestChannelConfig sends a test through a channel as the form has it, not
// yet saved. Editing a saved channel (ch.ID set), a secret sent back as
// Masked or left out is the saved one. Nothing is recorded.
func (e *Engine) TestChannelConfig(ch *NotificationChannel) error {
	if _, ok := secretKeys[ch.Type]; !ok {
		return errorf("unsupported channel type: %s", ch.Type)
	}
	test := copyChannel(ch)
	if ch.ID != "" {
		e.mu.RLock()
		existing, ok := e.channels[ch.ID]
		if ok {
			existing = copyChannel(existing)
		}
		e.mu.RUnlock()
		if !ok {
			return errorf("channel not found: %s", ch.ID)
		}
		keepSecrets(existing, test)
	}
	return e.send(test, NotificationMessage{
		Title: "Test alert", Body: "A test from nOS: this channel works.", Severity: SeverityInfo,
		Timestamp: e.now(), Hostname: e.hostname, State: "test",
	})
}
