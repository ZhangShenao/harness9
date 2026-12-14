package main

import "testing"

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
