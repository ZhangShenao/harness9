package main

import "testing"

func TestResolveListenAddr(t *testing.T) {
	t.Setenv("HARNESS9_ADDR", "127.0.0.1:9911")
	if got := resolveListenAddr(""); got != "127.0.0.1:9911" {
		t.Fatalf("resolveListenAddr(\"\") = %q, want env value", got)
	}
	if got := resolveListenAddr("127.0.0.1:9922"); got != "127.0.0.1:9922" {
		t.Fatalf("explicit --addr 应优先，got %q", got)
	}

	t.Setenv("HARNESS9_ADDR", "")
	if got := resolveListenAddr(""); got != "127.0.0.1:8787" {
		t.Fatalf("default address = %q, want 127.0.0.1:8787", got)
	}
}

func TestProviderLabelKunavo(t *testing.T) {
	for _, key := range []string{"LLM_PROVIDER", "OPENAI_API_KEY", "ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(key, "")
	}
	t.Setenv("KUNAVO_API_KEY", "fixture")
	if got := providerLabel(); got != "kunavo" {
		t.Fatalf("provider = %q, want kunavo", got)
	}
}
