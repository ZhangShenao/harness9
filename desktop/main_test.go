package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/appservice"
	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/provider/providertest"
)

func TestParseDesktopFlags(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantAuto bool
		wantMock bool
		wantWork string
	}{
		{
			name:     "all flags",
			args:     []string{"harness9", "--sse-console", "--sse-mock", "--sse-workdir", "/tmp/repo"},
			wantAuto: true, wantMock: true, wantWork: "/tmp/repo",
		},
		{
			name:     "equals form",
			args:     []string{"harness9", "--sse-workdir=/tmp/repo"},
			wantWork: "/tmp/repo",
		},
		{
			name:     "ignore launchservices psn and unknown flags",
			args:     []string{"harness9", "-psn_0_12345", "--unknown", "--sse-mock"},
			wantMock: true,
		},
		{
			name: "missing workdir value",
			args: []string{"harness9", "--sse-workdir"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			auto, mock, work := parseDesktopFlags(tc.args)
			if auto != tc.wantAuto || mock != tc.wantMock || work != tc.wantWork {
				t.Fatalf("parseDesktopFlags(%v) = (%v,%v,%q), want (%v,%v,%q)",
					tc.args, auto, mock, work, tc.wantAuto, tc.wantMock, tc.wantWork)
			}
		})
	}
}

func TestSSEConsoleURLAndEnv(t *testing.T) {
	got := sseConsoleURL("127.0.0.1:8787", "abc+def")
	if got != "http://127.0.0.1:8787/?token=abc%2Bdef" {
		t.Fatalf("sseConsoleURL = %q", got)
	}
	env := upsertEnv([]string{"PATH=/bin", "HARNESS9_API_TOKEN=old", "HOME=/tmp"}, "HARNESS9_API_TOKEN", "new")
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "HARNESS9_API_TOKEN=new") || strings.Contains(joined, "HARNESS9_API_TOKEN=old") {
		t.Fatalf("upsertEnv = %#v", env)
	}
}

func TestWailsResultArity(t *testing.T) {
	typ := reflect.TypeOf(&App{})
	for i := 0; i < typ.NumMethod(); i++ {
		method := typ.Method(i)
		if method.Type.NumOut() > 2 || (method.Type.NumOut() == 2 && method.Type.Out(1) != reflect.TypeFor[error]()) {
			t.Errorf("unsupported Wails result for %s", method.Name)
		}
	}
}

func TestSessionViewAndPermissionChange(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	svc, err := appservice.NewService(t.Context(), appservice.Config{
		WorkDir: t.TempDir(), HomeDir: app.homeDir, SandboxBackend: "off", Model: "initial",
		DisableEnvLoad: true, DisableObservability: true,
		ProviderFactory: func(string) (provider.LLMProvider, int, error) { return providertest.NewMock(), 10000, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	app.svc = svc
	v, err := app.NewSession()
	if err != nil || len(v.Sessions) != 1 || v.Active.ID == "" {
		t.Fatalf("new: %+v %v", v, err)
	}
	if _, err = app.SaveSettings("pending", "read_only", "seatbelt"); err != nil {
		t.Fatal(err)
	}
	info, err := app.RuntimeInfo()
	if err != nil || info.Mode != "default" || svc.GetModelInfo().Model != "initial" {
		t.Fatalf("active stack changed prematurely: %+v %v", info, err)
	}
	opened, err := app.OpenSession(v.Active.ID)
	if err != nil || opened.Active.ID != v.Active.ID {
		t.Fatalf("open: %+v %v", opened, err)
	}
	info, err = app.RuntimeInfo()
	if err != nil || info.Mode != "read_only" || strings.Join(info.Tools, ",") != "git_diff,git_status,list_tree,read_file,use_skill" {
		t.Fatalf("read only: %+v %v", info, err)
	}
}

func TestWelcomePreferences(t *testing.T) {
	home := t.TempDir()
	app := NewApp(home, "test")
	if _, err := app.SaveSettings("a", "read_only", "seatbelt"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveSettings("bad", "unknown", "off"); err == nil {
		t.Fatal("expected invalid preference to fail")
	}
	second := NewApp(home, "test")
	second.startup(t.Context())
	for _, a := range []*App{app, second} {
		p := a.Preferences()
		if p.Settings.Model != "a" || p.Settings.PermissionMode != "read_only" || p.Settings.SandboxBackend != "seatbelt" || len(p.PermissionModes) == 0 {
			t.Fatalf("unexpected preferences: %+v", p)
		}
	}
}
