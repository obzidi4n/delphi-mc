package capability

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"delphi.dev/delphi/internal/store"
	"delphi.dev/delphi/internal/wire"
)

type fakeDevCaller struct {
	node string
	req  wire.DevCloneRequest
}

func (f *fakeDevCaller) Call(_ context.Context, nodeID string, build func(requestID string) any, _ time.Duration) (json.RawMessage, error) {
	f.node = nodeID
	f.req = build("req_dev").(wire.DevCloneRequest)
	return json.Marshal(wire.DevCloneResult{Type: wire.TypeDevCloneResult, RequestID: "req_dev", OK: true})
}

func TestCreateDevClonesAndWhitelistsOwner(t *testing.T) {
	mojang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/profiles/minecraft/owner" {
			t.Errorf("unexpected mojang path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"11111111111111111111111111111111","name":"owner"}`))
	}))
	defer mojang.Close()
	fs := &fakeStore{servers: []store.Server{{
		ID: "s_prod", OrgID: "default", NodeID: "n_1", Name: "survival",
		Image: "delphi/java:21", Base: "paper", AcceptEULA: true, MemoryMB: 4096, Port: 25565,
		JarURL: "https://example.invalid/paper.jar", JarSHA256: strings.Repeat("a", 64),
		MCVersion: "1.21.11", Plugins: []store.ServerPlugin{{Project: "LuckPerms", Provider: "modrinth", Name: "luckperms.jar"}},
	}}}
	caller := &fakeDevCaller{}
	dev := &Dev{Store: fs, Servers: &Servers{Store: fs}, Hub: caller, HTTP: mojang.Client(), MojangBase: mojang.URL}
	result, err := dev.Create(context.Background(), testPrincipal, "s_prod", "owner", false, 25570)
	if err != nil {
		t.Fatal(err)
	}
	if result.Server.DevOf != "s_prod" || result.Server.Name != "survival dev" || result.Server.MemoryMB != 1024 || result.Server.Port != 25570 {
		t.Fatalf("dev server = %+v", result.Server)
	}
	if result.Server.DesiredState != "running" || len(result.Server.Plugins) != 1 {
		t.Fatalf("dev lifecycle/plugins = %+v", result.Server)
	}
	if caller.node != "n_1" || caller.req.SourceServerID != "s_prod" || caller.req.TargetServerID != result.Server.ID {
		t.Fatalf("clone request = %+v (node %s)", caller.req, caller.node)
	}
	if len(caller.req.Whitelist) != 1 || caller.req.Whitelist[0].Name != "owner" ||
		caller.req.Whitelist[0].UUID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("whitelist = %+v", caller.req.Whitelist)
	}
}

func TestPromotionPropertiesPreserveProductionBindings(t *testing.T) {
	dev := "server-port=25567\nwhite-list=true\nenforce-whitelist=true\nmotd=Dev\n"
	prod := "server-port=25565\nwhite-list=false\nenforce-whitelist=false\nlevel-name=world\n"
	got := promoteProperties(dev, prod)
	for _, want := range []string{"server-port=25565", "white-list=false", "enforce-whitelist=false", "level-name=world", "motd=Dev"} {
		if !strings.Contains(got, want) {
			t.Fatalf("promoted properties missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "25567") {
		t.Fatalf("dev port leaked into production properties:\n%s", got)
	}
}

func TestPromotionDropsProtectedKeysAbsentFromProduction(t *testing.T) {
	dev := "server-port=25567\nwhite-list=true\nenforce-whitelist=true\nmotd=Dev\n"
	prod := "server-port=25565\nmotd=Prod\n"
	got := promoteProperties(dev, prod)
	for _, unwanted := range []string{"white-list", "enforce-whitelist", "25567"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("protected key %q leaked from clone:\n%s", unwanted, got)
		}
	}
	for _, want := range []string{"server-port=25565", "motd=Dev"} {
		if !strings.Contains(got, want) {
			t.Fatalf("promoted properties missing %q:\n%s", want, got)
		}
	}
}

func TestPromotionIgnoresGeneratedPropertiesTimestamp(t *testing.T) {
	dev := "#Minecraft server properties\n#Sun Nov 29 00:56:25 UTC 2026\nserver-port=25567\nwhite-list=true\nmotd=Dev\n"
	prod := "#Minecraft server properties\n#Sat Nov 28 23:00:00 UTC 2026\nserver-port=25565\nwhite-list=false\nmotd=Prod\n"
	got := normalizePropertiesTimestamp(promoteProperties(dev, prod))
	if !strings.Contains(got, "#Minecraft server properties timestamp") || strings.Contains(got, "Sun Nov 29") {
		t.Fatalf("timestamp was not normalized:\n%s", got)
	}
	left := normalizePropertiesTimestamp("#Minecraft server properties\n#Sun Nov 29 00:56:25 UTC 2026\nmotd=same\n")
	right := normalizePropertiesTimestamp("#Minecraft server properties\n#Sat Nov 28 23:00:00 UTC 2026\nmotd=same\n")
	if left != right {
		t.Fatalf("timestamp-only difference survived normalization:\n%q\n%q", left, right)
	}
}

func TestPluginDiffReportsAddedRemovedChanged(t *testing.T) {
	dev := []store.ServerPlugin{
		{Project: "same", Provider: "modrinth", Version: "1.0", SHA256: "a"},
		{Project: "new", Provider: "modrinth", Version: "2.0", SHA256: "b"},
	}
	prod := []store.ServerPlugin{
		{Project: "same", Provider: "modrinth", Version: "0.9", SHA256: "c"},
		{Project: "old", Provider: "modrinth", Version: "1.0", SHA256: "d"},
	}
	got := pluginDiff(dev, prod)
	if len(got) != 3 {
		t.Fatalf("diff = %+v", got)
	}
	byProject := map[string]PromotionPluginChange{}
	for _, change := range got {
		byProject[change.Project] = change
	}
	if byProject["new"].Change != "added" || byProject["old"].Change != "removed" || byProject["same"].Change != "changed" {
		t.Fatalf("diff = %+v", got)
	}
}

func TestPromotionDiffShowsChangedLines(t *testing.T) {
	got := promotionDiff("server.properties", "motd=Production\nserver-port=25565\n", "motd=Dev\nserver-port=25567\n")
	for _, want := range []string{"-motd=Production", "+motd=Dev", "-server-port=25565", "+server-port=25567"} {
		if !strings.Contains(got, want) {
			t.Fatalf("diff missing %q:\n%s", want, got)
		}
	}
}

func TestPluginDiffReportsDisableAndEnable(t *testing.T) {
	active := []store.ServerPlugin{{Project: "p", Provider: "modrinth", Version: "1", SHA256: "a"}}
	disabled := []store.ServerPlugin{{Project: "p", Provider: "modrinth", Version: "1", SHA256: "a", Disabled: true}}
	got := pluginDiff(disabled, active)
	if len(got) != 1 || got[0].Change != "deactivated" {
		t.Fatalf("deactivate diff = %+v", got)
	}
	got = pluginDiff(active, disabled)
	if len(got) != 1 || got[0].Change != "activated" {
		t.Fatalf("activate diff = %+v", got)
	}
}
