package agent

import (
	"context"
	"testing"
	"time"

	"delphi.dev/delphi/internal/wire"
)

func TestRetryErrorsReappliesFailedRunningServers(t *testing.T) {
	specs := []wire.ServerSpec{
		{ID: "s_running", DesiredState: "running", Revision: 4},
		{ID: "s_stopped", DesiredState: "stopped", Revision: 3},
		{ID: "s_deleted", DesiredState: "running", Revision: 5, Deleted: true},
	}
	applied := make(map[string]bool)
	var sent []wire.ServerStateFrame
	r := &reconciler{
		last:     specs,
		reported: map[string]string{"s_running": "error", "s_stopped": "error"},
		apply: func(_ context.Context, spec wire.ServerSpec) (string, string) {
			applied[spec.ID] = true
			return "running", ""
		},
		send: func(_ context.Context, frame wire.ServerStateFrame) error {
			sent = append(sent, frame)
			return nil
		},
	}

	r.retryErrors(context.Background())

	if !applied["s_running"] {
		t.Fatal("failed running server was not retried")
	}
	if applied["s_stopped"] || applied["s_deleted"] {
		t.Fatalf("retried a non-running server: %+v", applied)
	}
	if len(sent) != 1 || sent[0].ServerID != "s_running" || sent[0].State != "running" {
		t.Fatalf("sent states = %+v", sent)
	}
}

func TestRetryErrorsSkipsHealthyServers(t *testing.T) {
	r := &reconciler{
		last:     []wire.ServerSpec{{ID: "s_ok", DesiredState: "running", Revision: 1}},
		reported: map[string]string{"s_ok": "running"},
		apply: func(context.Context, wire.ServerSpec) (string, string) {
			t.Fatal("healthy server was reapplied")
			return "", ""
		},
		send: func(context.Context, wire.ServerStateFrame) error {
			t.Fatal("healthy server emitted a state")
			return nil
		},
	}
	r.retryErrors(context.Background())
}

func TestRetryLoopRetriesUntilStateChanges(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := make(chan struct{}, 1)
	r := &reconciler{
		last:     []wire.ServerSpec{{ID: "s_1", DesiredState: "running", Revision: 1}},
		reported: map[string]string{"s_1": "error"},
		apply:    func(context.Context, wire.ServerSpec) (string, string) { return "running", "" },
		send:     func(context.Context, wire.ServerStateFrame) error { sent <- struct{}{}; return nil },
	}
	go r.retryLoop(ctx, 10*time.Millisecond)
	select {
	case <-sent:
	case <-time.After(time.Second):
		t.Fatal("retry loop did not recover the failed server")
	}
}
