package fakesite

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
)

// keyRecord is one idempotency key, as the plugin stores it: the method,
// route and a fingerprint of the parameters, and the first answer.
type keyRecord struct {
	method, route, fingerprint string
	status                     int
	body                       []byte
	// busy counts how many more repeats find the first request still running.
	busy int
}

// HoldKey makes the next n requests with this key find it still in progress
// (409 sitechorus_idempotency_in_progress with Retry-After: 5).
func (s *Site) HoldKey(key string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.keys[ownerKey(FixtureToken, key)]
	if rec == nil {
		rec = &keyRecord{}
		s.keys[ownerKey(FixtureToken, key)] = rec
	}
	rec.busy = n
}

func ownerKey(token, key string) string { return token + "\x00" + key }

// idempotent runs a write once per key and replays its answer, following
// api.md: same method, route and parameters replay with Idempotent-Replayed:
// true; anything else is 409 sitechorus_idempotency_conflict.
func (s *Site) idempotent(w http.ResponseWriter, r *http.Request, def *routeDef, c *call, route, key string) {
	if len(key) > 255 || !visibleASCII(key) {
		status, out := apiError(400, "sitechorus_invalid_idempotency_key", "The idempotency key must be 1 to 255 visible ASCII characters.", nil)
		writeJSON(w, status, nil, s.decorate(w, r, c, def, status, out))
		return
	}
	fp := fingerprint(c)
	id := ownerKey(c.caller.token, key)
	s.mu.Lock()
	rec := s.keys[id]
	if rec != nil && rec.busy > 0 {
		rec.busy--
		s.mu.Unlock()
		w.Header().Set("Retry-After", "5")
		status, out := apiError(409, "sitechorus_idempotency_in_progress", "A request with this idempotency key is still running. Try again in a few seconds.", nil)
		writeJSON(w, status, nil, s.decorate(w, r, c, def, status, out))
		return
	}
	if rec != nil && rec.status != 0 {
		s.mu.Unlock()
		if rec.method != r.Method || rec.route != route || rec.fingerprint != fp {
			status, out := apiError(409, "sitechorus_idempotency_conflict", "This idempotency key was already used for a different request.", nil)
			writeJSON(w, status, nil, s.decorate(w, r, c, def, status, out))
			return
		}
		writeRaw(w, rec.status, http.Header{"Idempotent-Replayed": {"true"}}, rec.body)
		return
	}
	s.mu.Unlock()
	status, out := def.handle(s, r, c)
	body, err := json.Marshal(s.decorate(w, r, c, def, status, out))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.mu.Lock()
	s.keys[id] = &keyRecord{method: r.Method, route: route, fingerprint: fp, status: status, body: body}
	s.mu.Unlock()
	writeRaw(w, status, nil, body)
}

// fingerprint hashes the query and body parameters with sorted keys.
func fingerprint(c *call) string {
	params := map[string]any{}
	for k, v := range c.query {
		params["query:"+k] = v
	}
	for k, v := range c.body {
		params["body:"+k] = v
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		b, _ := json.Marshal(params[k])
		h.Write([]byte(k))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func visibleASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
