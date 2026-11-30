package apps

import (
	"encoding/json"
	"regexp"
	"sort"

	"nos/backend/nosd/pkg/apps"
)

// secretName catches secrets in apps whose schema doesn't mark them.
var secretName = regexp.MustCompile(`(?i)(PASSWORD|PASSWD|SECRET|TOKEN|API_?KEY|PRIVATE_?KEY)`)

// secretParams are the install params that are secrets: marked
// "format": "password" or writeOnly in the app's schema, or named like one.
func secretParams(schema []byte, params map[string]interface{}) map[string]bool {
	out := map[string]bool{}
	if len(schema) > 0 {
		var s struct {
			Properties map[string]struct {
				Format    string `json:"format"`
				WriteOnly bool   `json:"writeOnly"`
			} `json:"properties"`
		}
		if json.Unmarshal(schema, &s) == nil {
			for k, p := range s.Properties {
				if p.Format == "password" || p.WriteOnly {
					out[k] = true
				}
			}
		}
	}
	for k := range params {
		if secretName.MatchString(k) {
			out[k] = true
		}
	}
	return out
}

// WithoutSecrets is app as the API shows it: its install params without the
// secret ones (passwords, keys, tokens), and the names of the secrets that are
// set. The API returned them as given, to every signed-in user.
func (m *Manager) WithoutSecrets(app apps.InstalledApp) (apps.InstalledApp, []string) {
	schema, _ := m.GetSchema(app.ID)
	return withoutSecrets(app, schema)
}

func withoutSecrets(app apps.InstalledApp, schema []byte) (apps.InstalledApp, []string) {
	secret := secretParams(schema, app.Params)
	if len(secret) == 0 || len(app.Params) == 0 {
		return app, nil
	}
	params := make(map[string]interface{}, len(app.Params))
	var set []string
	for k, v := range app.Params {
		if secret[k] {
			if s, ok := v.(string); !ok || s != "" {
				set = append(set, k)
			}
			continue
		}
		params[k] = v
	}
	sort.Strings(set)
	app.Params = params
	return app, set
}
