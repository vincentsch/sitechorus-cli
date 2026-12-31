package version

import (
	"runtime/debug"
	"testing"
)

func TestBuildMetadata(t *testing.T) {
	revision := "4344eefb93b8a1c2d3e4f5a6b7c8d9e0f1a2b3c4"
	tagged := &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}, Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: revision}}}
	for _, tc := range []struct {
		name, override, commit  string
		info                    *debug.BuildInfo
		wantVersion, wantCommit string
	}{
		{"overrides", "v0.1.0", "abc1234", tagged, "0.1.0", "abc1234"},
		{"installed module", "", "", tagged, "1.2.3", "4344eef"},
		{"source", "", "", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "dev", "dev"},
		{"untagged checkout", "", "", &debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-20261020210344-4344eefb93b8+dirty"}, Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: revision}}}, "dev", "4344eef"},
		{"module pseudo-version", "", "", &debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-20261020210344-4344eefb93b8"}}, "0.0.0-20261020210344-4344eefb93b8", "dev"},
		{"missing", "", "", nil, "dev", "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, c := resolve(tc.override, tc.commit, tc.info)
			if v != tc.wantVersion || c != tc.wantCommit {
				t.Fatalf("got %s %s, want %s %s", v, c, tc.wantVersion, tc.wantCommit)
			}
		})
	}
}
