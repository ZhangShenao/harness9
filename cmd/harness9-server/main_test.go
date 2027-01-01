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

func TestResolveAPIToken(t *testing.T) {
	t.Setenv("HARNESS9_API_TOKEN", "env-token")
	got, generated, err := resolveAPIToken("")
	if err != nil || generated || got != "env-token" {
		t.Fatalf("env token = %q generated=%v err=%v", got, generated, err)
	}
	got, generated, err = resolveAPIToken("flag-token")
	if err != nil || generated || got != "flag-token" {
		t.Fatalf("flag token = %q generated=%v err=%v", got, generated, err)
	}

	t.Setenv("HARNESS9_API_TOKEN", "")
	got, generated, err = resolveAPIToken("")
	if err != nil || !generated || got == "" {
		t.Fatalf("generated token = %q generated=%v err=%v", got, generated, err)
	}
}

func TestConsoleURLWithToken(t *testing.T) {
	got := consoleURLWithToken("http://127.0.0.1:8787", "abc+def&x")
	if got != "http://127.0.0.1:8787/?token=abc%2Bdef%26x" {
		t.Fatalf("consoleURLWithToken = %q", got)
	}
}

func TestAllowedHostsForListen(t *testing.T) {
	got := allowedHostsForListen("127.0.0.1:8787", []string{"extra.internal"})
	if len(got) != 1 || got[0] != "extra.internal" {
		t.Fatalf("loopback listen hosts = %#v", got)
	}
	got = allowedHostsForListen("192.168.1.20:8787", nil)
	if len(got) != 1 || got[0] != "192.168.1.20" {
		t.Fatalf("lan listen hosts = %#v", got)
	}
	got = allowedHostsForListen("0.0.0.0:8787", []string{"harness.internal"})
	if len(got) != 1 || got[0] != "harness.internal" {
		t.Fatalf("wildcard listen hosts = %#v", got)
	}
}

func TestProviderLabelKunavo(t *testing.T) {
	for _, key := range []string{"LLM_PROVIDER", "OPENAI_API_KEY", "ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "ATLASCLOUD_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(key, "")
	}
	t.Setenv("KUNAVO_API_KEY", "fixture")
	if got := providerLabel(); got != "kunavo" {
		t.Fatalf("provider = %q, want kunavo", got)
	}
}

func TestProviderLabelAtlasCloud(t *testing.T) {
	for _, key := range []string{"LLM_PROVIDER", "OPENAI_API_KEY", "ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "KUNAVO_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(key, "")
	}
	t.Setenv("ATLASCLOUD_API_KEY", "fixture")
	if got := providerLabel(); got != "atlascloud" {
		t.Fatalf("provider = %q, want atlascloud", got)
	}
}
