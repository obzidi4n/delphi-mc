//go:build e2e

package e2e_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"delphi.dev/delphi/internal/apiclient"
	"delphi.dev/delphi/internal/apitypes"
)

func TestE2EClonePromotionLifecycle(t *testing.T) {
	base := os.Getenv("DELPHI_E2E_BASE")
	token := os.Getenv("DELPHI_E2E_TOKEN")
	if base == "" || token == "" {
		t.Skip("set DELPHI_E2E_BASE and DELPHI_E2E_TOKEN to run live e2e tests")
	}
	template := envOr("DELPHI_E2E_TEMPLATE", "builtin-dev")
	owner := envOr("DELPHI_E2E_OWNER", "obzidi4n")
	hc := &http.Client{Timeout: 2 * time.Minute}
	if os.Getenv("DELPHI_E2E_INSECURE") == "1" {
		hc.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	client := apiclient.New(base, hc, token)
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Minute)
	defer cancel()
	stamp := time.Now().UnixNano()
	sourceName := fmt.Sprintf("e2e-src-%d", stamp)

	var sourceID, cloneID, sourceNameForDelete, cloneNameForDelete string
	restore := stopRunningServers(ctx, t, client)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cleanupCancel()
		stopAndDelete(cleanupCtx, t, client, cloneID, cloneNameForDelete)
		stopAndDelete(cleanupCtx, t, client, sourceID, sourceNameForDelete)
		for _, id := range restore {
			started, err := client.PowerServer(cleanupCtx, id, apitypes.PowerRequest{Action: "start"})
			if err != nil {
				t.Logf("cleanup start %s: %v", id, err)
				continue
			}
			waitRunningQuiet(cleanupCtx, t, client, id, started.DesiredRevision, 2*time.Minute)
		}
	})

	t.Log("create source server from template")
	created, err := client.CreateServer(ctx, apitypes.ServerCreateRequest{
		Name: sourceName, NodeID: "auto", AcceptEULA: true,
		MemoryMB: 1024, CPUCores: floatPtr(1),
		DesiredState: strPtr("stopped"), Template: &template,
		Overrides: map[string]string{"memory_mb": "1024", "cpu_cores": "1"},
	})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	sourceID, sourceNameForDelete = created.ID, created.Name
	if created.Base == "" || created.MCVersion == nil {
		t.Fatalf("created server lacks template metadata: %+v", created)
	}
	t.Logf("created %s (%s %s, node %s)", created.Name, created.Base, *created.MCVersion, created.NodeID)

	t.Log("start source server")
	started, err := client.PowerServer(ctx, sourceID, apitypes.PowerRequest{Action: "start"})
	if err != nil {
		t.Fatalf("start source: %v", err)
	}
	waitAppliedRunning(ctx, t, client, sourceID, started.DesiredRevision, 6*time.Minute)
	waitBooted(ctx, t, client, sourceID, 6*time.Minute)

	t.Log("clone source with a fresh world")
	fresh := true
	clone, err := client.CreateDevServer(ctx, sourceID, apitypes.DevCreateRequest{
		OwnerUsername: owner, FreshWorld: &fresh,
	})
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	cloneID, cloneNameForDelete = clone.ID, clone.Name
	if clone.DevOf == nil || *clone.DevOf != sourceID {
		t.Fatalf("clone source = %v, want %s", clone.DevOf, sourceID)
	}
	waitRunning(ctx, t, client, cloneID, 6*time.Minute)
	waitBooted(ctx, t, client, cloneID, 6*time.Minute)
	t.Logf("clone %s on port %d", clone.Name, clone.Port)

	t.Log("untouched clone has no promotion differences")
	preview, err := client.PreviewDevPromotion(ctx, cloneID)
	if err != nil {
		t.Fatalf("preview untouched clone: %v", err)
	}
	if len(preview.Plugins) != 0 || len(preview.Files) != 0 {
		for _, file := range preview.Files {
			if file.Diff != nil {
				t.Logf("unexpected diff for %s:\n%s", file.Path, *file.Diff)
			}
		}
		t.Fatalf("untouched clone differs: plugins=%+v files=%+v", preview.Plugins, preview.Files)
	}

	t.Log("install plugin and change a setting on the clone")
	plugin, err := client.InstallServerPlugin(ctx, cloneID, apitypes.PluginInstallRequest{
		Provider: "modrinth", Project: "luckperms",
	})
	if err != nil {
		t.Fatalf("install plugin on clone: %v", err)
	}
	if !strings.EqualFold(plugin.Plugin.Project, "luckperms") {
		t.Fatalf("installed plugin = %+v", plugin.Plugin)
	}
	content, err := client.ReadServerFile(ctx, cloneID, "server.properties")
	if err != nil {
		t.Fatalf("read clone server.properties: %v", err)
	}
	marker := fmt.Sprintf("e2e-clone-%d", stamp)
	changed := replaceProperty(content.Content, "motd", marker)
	if _, err := client.WriteServerFile(ctx, cloneID, apitypes.FileWriteRequest{
		Path: "server.properties", Content: changed, ExpectedSHA256: &content.SHA256,
	}); err != nil {
		t.Fatalf("write clone server.properties: %v", err)
	}

	t.Log("promote plugin and setting to production")
	preview, err = client.PreviewDevPromotion(ctx, cloneID)
	if err != nil {
		t.Fatalf("preview changed clone: %v", err)
	}
	if len(preview.Plugins) == 0 || !hasFile(preview.Files, "server.properties") {
		t.Fatalf("changed clone preview = %+v", preview)
	}
	result, err := client.PromoteDevChanges(ctx, cloneID, apitypes.PromotionRequest{
		Plugins: true, Files: []string{"server.properties"},
	})
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if result.Plugins == 0 || result.Files == 0 {
		t.Fatalf("promotion result = %+v", result)
	}

	t.Log("restart production and verify promoted state")
	restarted, err := client.PowerServer(ctx, sourceID, apitypes.PowerRequest{Action: "restart"})
	if err != nil {
		t.Fatalf("restart source: %v", err)
	}
	waitAppliedRunning(ctx, t, client, sourceID, restarted.DesiredRevision, 6*time.Minute)
	source, err := client.GetServer(ctx, sourceID)
	if err != nil {
		t.Fatalf("get source: %v", err)
	}
	if !hasPlugin(source.Plugins, "luckperms") {
		t.Fatalf("production plugins = %+v", source.Plugins)
	}
	props, err := client.ReadServerFile(ctx, sourceID, "server.properties")
	if err != nil {
		t.Fatalf("read production server.properties: %v", err)
	}
	if !strings.Contains(props.Content, "motd="+marker) {
		t.Fatalf("promoted setting missing from production: %s", props.Content)
	}
	t.Logf("production restarted with %d plugin(s), motd=%s", len(source.Plugins), marker)
}

func TestE2ECloneCustomPortInheritedPluginAndReclone(t *testing.T) {
	base := os.Getenv("DELPHI_E2E_BASE")
	token := os.Getenv("DELPHI_E2E_TOKEN")
	if base == "" || token == "" {
		t.Skip("set DELPHI_E2E_BASE and DELPHI_E2E_TOKEN to run live e2e tests")
	}
	template := envOr("DELPHI_E2E_TEMPLATE", "builtin-dev")
	owner := envOr("DELPHI_E2E_OWNER", "obzidi4n")
	hc := &http.Client{Timeout: 2 * time.Minute}
	if os.Getenv("DELPHI_E2E_INSECURE") == "1" {
		hc.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	client := apiclient.New(base, hc, token)
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Minute)
	defer cancel()
	stamp := time.Now().UnixNano()
	sourceName := fmt.Sprintf("e2e-variants-%d", stamp)
	customPort := freeTCPPort(t)
	t.Logf("using custom port %d", customPort)

	var sourceID, sourceNameForDelete string
	var cloneIDs []string
	cloneNames := map[string]string{}
	restore := stopRunningServers(ctx, t, client)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cleanupCancel()
		for i := len(cloneIDs) - 1; i >= 0; i-- {
			stopAndDelete(cleanupCtx, t, client, cloneIDs[i], cloneNames[cloneIDs[i]])
		}
		stopAndDelete(cleanupCtx, t, client, sourceID, sourceNameForDelete)
		for _, id := range restore {
			started, err := client.PowerServer(cleanupCtx, id, apitypes.PowerRequest{Action: "start"})
			if err != nil {
				t.Logf("cleanup start %s: %v", id, err)
				continue
			}
			waitRunningQuiet(cleanupCtx, t, client, id, started.DesiredRevision, 2*time.Minute)
		}
	})

	created, err := client.CreateServer(ctx, apitypes.ServerCreateRequest{
		Name: sourceName, NodeID: "auto", AcceptEULA: true,
		MemoryMB: 1024, CPUCores: floatPtr(1),
		DesiredState: strPtr("stopped"), Template: &template,
		Overrides: map[string]string{"memory_mb": "1024", "cpu_cores": "1"},
	})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	sourceID, sourceNameForDelete = created.ID, created.Name
	started, err := client.PowerServer(ctx, sourceID, apitypes.PowerRequest{Action: "start"})
	if err != nil {
		t.Fatalf("start source: %v", err)
	}
	waitAppliedRunning(ctx, t, client, sourceID, started.DesiredRevision, 6*time.Minute)
	waitBooted(ctx, t, client, sourceID, 6*time.Minute)

	if _, err := client.InstallServerPlugin(ctx, sourceID, apitypes.PluginInstallRequest{
		Provider: "modrinth", Project: "luckperms",
	}); err != nil {
		t.Fatalf("install source plugin: %v", err)
	}

	fresh := false
	clone, err := client.CreateDevServer(ctx, sourceID, apitypes.DevCreateRequest{
		OwnerUsername: owner, FreshWorld: &fresh, Port: &customPort,
	})
	if err != nil {
		t.Fatalf("custom-port clone: %v", err)
	}
	cloneIDs = append(cloneIDs, clone.ID)
	cloneNames[clone.ID] = clone.Name
	if clone.Port != customPort {
		t.Fatalf("clone port = %d, want %d", clone.Port, customPort)
	}
	waitRunning(ctx, t, client, clone.ID, 6*time.Minute)
	waitBooted(ctx, t, client, clone.ID, 6*time.Minute)
	if !hasPlugin(clone.Plugins, "luckperms") {
		t.Fatalf("clone did not inherit source plugin: %+v", clone.Plugins)
	}
	t.Logf("custom-port clone %s inherited plugin on port %d", clone.Name, clone.Port)

	// Delete the clone and verify it disappears from the source's active list.
	if _, err := client.DeleteServer(ctx, clone.ID, clone.Name); err != nil {
		t.Fatalf("delete clone: %v", err)
	}
	for i, id := range cloneIDs {
		if id == clone.ID {
			cloneIDs = append(cloneIDs[:i], cloneIDs[i+1:]...)
			delete(cloneNames, id)
			break
		}
	}
	waitNoClones(ctx, t, client, sourceID, 2*time.Minute)

	secondFresh := true
	secondPort := freeTCPPort(t)
	second, err := client.CreateDevServer(ctx, sourceID, apitypes.DevCreateRequest{
		OwnerUsername: owner, FreshWorld: &secondFresh, Port: &secondPort,
	})
	if err != nil {
		t.Fatalf("second clone: %v", err)
	}
	cloneIDs = append(cloneIDs, second.ID)
	cloneNames[second.ID] = second.Name
	if second.Port != secondPort {
		t.Fatalf("second clone port = %d, want %d", second.Port, secondPort)
	}
	if second.Name == clone.Name {
		t.Fatalf("reclone reused deleted clone name %q", second.Name)
	}
	waitRunning(ctx, t, client, second.ID, 6*time.Minute)
	waitBooted(ctx, t, client, second.ID, 6*time.Minute)
	if !hasPlugin(second.Plugins, "luckperms") {
		t.Fatalf("reclone did not inherit source plugin: %+v", second.Plugins)
	}
	t.Logf("reclone %s on reused custom port %d", second.Name, second.Port)
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func waitNoClones(ctx context.Context, t *testing.T, client *apiclient.Client, sourceID string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		list, err := client.ListDevServers(ctx, sourceID)
		if err != nil {
			t.Fatalf("list clones: %v", err)
		}
		if len(list.Items) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("clone deletion did not settle: %+v", list.Items)
		}
		time.Sleep(time.Second)
	}
}

func stopRunningServers(ctx context.Context, t *testing.T, client *apiclient.Client) []string {
	if os.Getenv("DELPHI_E2E_STOP_RUNNING") != "1" {
		return nil
	}
	list, err := client.ListServers(ctx, nil, nil)
	if err != nil {
		t.Fatalf("list servers before e2e: %v", err)
	}
	var stopped []string
	for _, srv := range list.Items {
		if srv.ObservedState != "running" {
			continue
		}
		if _, err := client.PowerServer(ctx, srv.ID, apitypes.PowerRequest{Action: "stop"}); err != nil {
			t.Fatalf("stop %s for e2e: %v", srv.Name, err)
		}
		waitStopped(ctx, t, client, srv.ID, 2*time.Minute)
		stopped = append(stopped, srv.ID)
	}
	if len(stopped) > 0 {
		t.Logf("temporarily stopped %d running server(s) for e2e", len(stopped))
	}
	return stopped
}

func waitRunning(ctx context.Context, t *testing.T, client *apiclient.Client, id string, timeout time.Duration) {
	t.Helper()
	waitAppliedRunning(ctx, t, client, id, 0, timeout)
}

func waitAppliedRunning(ctx context.Context, t *testing.T, client *apiclient.Client, id string, revision int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		srv, err := client.GetServer(ctx, id)
		if err != nil {
			t.Fatalf("poll %s: %v", id, err)
		}
		if (srv.SummaryState == "running" || srv.ObservedState == "running") && srv.AppliedRevision >= revision {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not reach running revision %d; state=%q applied=%d desired=%d error=%v",
				id, revision, srv.SummaryState, srv.AppliedRevision, srv.DesiredRevision, srv.LastError)
		}
		time.Sleep(2 * time.Second)
	}
}

func waitBooted(ctx context.Context, t *testing.T, client *apiclient.Client, id string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		file, err := client.ReadServerFile(ctx, id, "server.properties")
		if err == nil && strings.HasPrefix(strings.TrimSpace(file.Content), "#Minecraft server properties") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not finish booting; server.properties was not written", id)
		}
		time.Sleep(time.Second)
	}
}

func waitStopped(ctx context.Context, t *testing.T, client *apiclient.Client, id string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		srv, err := client.GetServer(ctx, id)
		if err != nil {
			t.Fatalf("poll %s: %v", id, err)
		}
		if srv.SummaryState == "stopped" || srv.ObservedState == "stopped" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not stop; state=%q desired=%q error=%v", id, srv.SummaryState, srv.DesiredState, srv.LastError)
		}
		time.Sleep(time.Second)
	}
}

func stopAndDelete(ctx context.Context, t *testing.T, client *apiclient.Client, id, name string) {
	if id == "" {
		return
	}
	_, _ = client.PowerServer(ctx, id, apitypes.PowerRequest{Action: "stop"})
	waitStoppedQuiet(ctx, client, id, time.Minute)
	deleteServer(ctx, t, client, id, name)
}

func waitStoppedQuiet(ctx context.Context, client *apiclient.Client, id string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		srv, err := client.GetServer(ctx, id)
		if err != nil || srv.SummaryState == "stopped" || srv.ObservedState == "stopped" {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(time.Second)
	}
}

func waitRunningQuiet(ctx context.Context, t *testing.T, client *apiclient.Client, id string, revision int64, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		srv, err := client.GetServer(ctx, id)
		if err == nil && srv.AppliedRevision >= revision &&
			(srv.SummaryState == "running" || srv.ObservedState == "running") {
			return
		}
		if time.Now().After(deadline) {
			t.Logf("cleanup restore %s did not reach running", id)
			return
		}
		time.Sleep(2 * time.Second)
	}
}

func deleteServer(ctx context.Context, t *testing.T, client *apiclient.Client, id, name string) {
	if id == "" {
		return
	}
	if _, err := client.DeleteServer(ctx, id, name); err != nil {
		t.Logf("cleanup delete %s: %v", name, err)
	}
}

func hasFile(files []apitypes.PromotionFileChange, path string) bool {
	for _, file := range files {
		if file.Path == path {
			return true
		}
	}
	return false
}

func hasPlugin(plugins []apitypes.ServerPlugin, project string) bool {
	for _, plugin := range plugins {
		if strings.EqualFold(plugin.Project, project) {
			return true
		}
	}
	return false
}

func replaceProperty(content, key, value string) string {
	lines := strings.Split(content, "\n")
	found := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, ok := strings.Cut(trimmed, "=")
		if ok && strings.TrimSpace(k) == key {
			lines[i] = key + "=" + value
			found = true
		}
	}
	if !found {
		lines = append(lines, key+"="+value)
	}
	return strings.Join(lines, "\n")
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func strPtr(value string) *string     { return &value }
func floatPtr(value float64) *float64 { return &value }
