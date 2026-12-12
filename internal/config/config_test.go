package config

import (
	"reflect"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.RateLimit != 1 || c.RateBurst != 1 || c.TrustProxy || c.Bypassers != nil || c.PublicURL != DefaultPublicURL {
		t.Fatalf("unexpected defaults %+v", c)
	}
}

func TestBypassers(t *testing.T) {
	c, err := Load(env(map[string]string{"THROTTLE_BYPASSERS": "key1, key2 ,, key3 "}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"key1", "key2", "key3"}; !reflect.DeepEqual(c.Bypassers, want) {
		t.Fatalf("got %q, want %q", c.Bypassers, want)
	}
}

func TestOverrides(t *testing.T) {
	c, err := Load(env(map[string]string{
		"PORT": "9000", "KAAS_RATE_LIMIT": "2.5", "KAAS_RATE_BURST": "3", "KAAS_TRUST_PROXY": "true",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":9000" || c.RateLimit != 2.5 || c.RateBurst != 3 || !c.TrustProxy {
		t.Fatalf("got %+v", c)
	}
}

func TestInvalid(t *testing.T) {
	for _, kv := range [][2]string{
		{"KAAS_RATE_LIMIT", "0"}, {"KAAS_RATE_LIMIT", "x"},
		{"KAAS_RATE_BURST", "0"}, {"KAAS_TRUST_PROXY", "maybe"},
	} {
		if _, err := Load(env(map[string]string{kv[0]: kv[1]})); err == nil {
			t.Errorf("%s=%s: expected an error", kv[0], kv[1])
		}
	}
}

func TestPublicURL(t *testing.T) {
	for in, want := range map[string]string{
		"auto":                        "",
		"http://localhost:8080":       "http://localhost:8080",
		"https://staging.example.org": "https://staging.example.org",
	} {
		c, err := Load(env(map[string]string{"KAAS_PUBLIC_URL": in}))
		if err != nil || c.PublicURL != want {
			t.Errorf("KAAS_PUBLIC_URL=%q: got %q, %v; want %q", in, c.PublicURL, err, want)
		}
	}
}
