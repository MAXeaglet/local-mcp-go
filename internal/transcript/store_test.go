package transcript

import (
	"strings"
	"testing"
)

func TestStoreSyncIdempotentRegenerateAndScrub(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	bigBase64 := "data:image/png;base64," + strings.Repeat("A", 1024)
	resp, err := st.SyncTurns(SyncRequest{
		Source:       "gemini_web",
		SourceChatID: "web:abc12345",
		Title:        "Design Review",
		Turns: []TurnInput{
			{TurnIndex: 1, Role: "user", Text: "Please check this screenshot " + bigBase64},
			{TurnIndex: 1, Role: "assistant", Text: "Initial analysis complete."},
		},
	})
	if err != nil {
		t.Fatalf("SyncTurns failed: %v", err)
	}
	if !resp.OK || resp.Accepted != 2 || resp.Deduped != 0 || resp.Rev != 2 {
		t.Fatalf("unexpected sync response: %+v", resp)
	}

	// Re-sending identical turns must be 100% idempotent without bumping rev.
	resp2, err := st.SyncTurns(SyncRequest{
		Source:       "gemini_web",
		SourceChatID: "web:abc12345",
		Turns: []TurnInput{
			{TurnIndex: 1, Role: "user", Text: "Please check this screenshot " + bigBase64},
			{TurnIndex: 1, Role: "assistant", Text: "Initial analysis complete."},
		},
	})
	if err != nil {
		t.Fatalf("second SyncTurns failed: %v", err)
	}
	if resp2.Accepted != 0 || resp2.Deduped != 2 || resp2.Rev != 2 {
		t.Fatalf("expected idempotent dedupe with rev=2, got %+v", resp2)
	}

	// Regenerating assistant turn 1 appends a new version with supersedes_hash and bumps rev.
	resp3, err := st.SyncTurns(SyncRequest{
		Source:       "gemini_web",
		SourceChatID: "web:abc12345",
		Turns: []TurnInput{
			{TurnIndex: 1, Role: "assistant", Text: "Regenerated deeper analysis."},
		},
	})
	if err != nil {
		t.Fatalf("regenerate SyncTurns failed: %v", err)
	}
	if resp3.Accepted != 1 || resp3.Rev != 3 {
		t.Fatalf("expected accepted=1 rev=3 on regenerate, got %+v", resp3)
	}

	// Recall without include_superseded returns only latest version and scrubbed inline blob.
	rec, err := st.Recall(RecallQuery{SessionID: resp.LogicalSessionID, TurnRange: "1"}, "mcp-1")
	if err != nil {
		t.Fatalf("Recall failed: %v", err)
	}
	if len(rec.Turns) != 2 {
		t.Fatalf("expected 2 deduplicated turns, got %d", len(rec.Turns))
	}
	if strings.Contains(rec.Turns[0].Text, strings.Repeat("A", 100)) || !strings.Contains(rec.Turns[0].Text, "[inline-blob:image/png") {
		t.Fatalf("expected inline base64 blob to be scrubbed, got %q", rec.Turns[0].Text)
	}
	if rec.Turns[1].Text != "Regenerated deeper analysis." || rec.Turns[1].SupersedesHash == "" {
		t.Fatalf("expected regenerated turn with supersedes_hash, got %+v", rec.Turns[1])
	}

	// Recall with include_superseded returns all 3 records.
	recAll, err := st.Recall(RecallQuery{SessionID: resp.LogicalSessionID, IncludeSuperseded: true}, "mcp-1")
	if err != nil {
		t.Fatalf("Recall include_superseded failed: %v", err)
	}
	if len(recAll.Turns) != 3 {
		t.Fatalf("expected 3 total records with superseded, got %d", len(recAll.Turns))
	}
}

func TestCommitCASStaleContextDriftAndCrossChatBind(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	syncResp, err := st.SyncTurns(SyncRequest{
		SourceChatID: "web:old_thread_01",
		Title:        "Long Workflow",
		Turns: []TurnInput{
			{TurnIndex: 1, Role: "user", Text: "Use T0 pipeline and avoid legacy edit model."},
			{TurnIndex: 1, Role: "assistant", Text: "Locked T0 pipeline."},
		},
	})
	if err != nil {
		t.Fatalf("SyncTurns: %v", err)
	}
	sid := syncResp.LogicalSessionID

	// Bind MCP session A via ResumeSession
	res, err := st.ResumeSession(sid, "", "mcp-sess-A", 6, 8)
	if err != nil {
		t.Fatalf("ResumeSession: %v", err)
	}
	if res.Session.Rev != 2 {
		t.Fatalf("expected rev=2, got %d", res.Session.Rev)
	}

	// Record a tool event — must NOT trigger drift on itself.
	st.RecordToolEvent("mcp-sess-A", "read_file", true, 12, "path=README.md")
	if drift := st.CheckSessionDrift("mcp-sess-A"); drift != nil {
		t.Fatalf("expected no drift after own tool event, got %+v", drift)
	}

	// Valid CAS commit at rev=2 -> rev=3
	exp2 := int64(2)
	goal := "Ship reliable session recall"
	c1, err := st.CommitState(CommitRequest{
		SessionID:    sid,
		ExpectedRev:  &exp2,
		Goal:         &goal,
		AddMust:      []string{"Always verify live before push"},
		AddNever:     []string{"Never use legacy edit model"},
		AddArtifacts: []string{"/out/batch_01"},
		Decision:     "Switched back to T0 pipeline",
	}, "mcp-sess-A")
	if err != nil || !c1.OK || c1.Rev != 3 {
		t.Fatalf("expected successful commit rev=3, got c1=%+v err=%v", c1, err)
	}

	// Out-of-band turn sync advances rev 3 -> 5 (simulating browser capture / second terminal)
	_, err = st.SyncTurns(SyncRequest{
		SourceChatID: "web:old_thread_01",
		Turns: []TurnInput{
			{TurnIndex: 2, Role: "user", Text: "Confirm batch_02 completed 16/16."},
			{TurnIndex: 2, Role: "assistant", Text: "Confirmed batch_02 16/16 saved."},
		},
	})
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}

	// mcp-sess-A now sees a single drift notice (rev 3 -> 5), then silence on repeat check.
	drift1 := st.CheckSessionDrift("mcp-sess-A")
	if drift1 == nil || drift1.LastSeenRev != 3 || drift1.CurrentRev != 5 || drift1.BehindBy != 2 {
		t.Fatalf("expected drift 3->5, got %+v", drift1)
	}
	if drift2 := st.CheckSessionDrift("mcp-sess-A"); drift2 != nil {
		t.Fatalf("expected no duplicate drift notice at same rev, got %+v", drift2)
	}

	// Stale commit with expected_rev=3 must fail with STALE_CONTEXT and include missing turns.
	exp3 := int64(3)
	staleRes, err := st.CommitState(CommitRequest{
		SessionID:   sid,
		ExpectedRev: &exp3,
		Decision:    "Stale decision from rolled-back context",
	}, "mcp-sess-A")
	if err != nil {
		t.Fatalf("stale CommitState returned error instead of structured STALE_CONTEXT: %v", err)
	}
	if staleRes.OK || staleRes.Code != "STALE_CONTEXT" || staleRes.Rev != 5 {
		t.Fatalf("expected STALE_CONTEXT rev=5, got %+v", staleRes)
	}
	if staleRes.MissingDelta == nil || len(staleRes.MissingDelta.Turns) != 2 {
		t.Fatalf("expected 2 missing turns in delta, got %+v", staleRes.MissingDelta)
	}

	// Bind a brand-new Gemini Web chat URL to the same logical session and verify lossless resume + recall.
	bindResp, err := st.BindChat(BindRequest{
		SourceChatID:     "web:fresh_thread_02",
		LogicalSessionID: sid,
	})
	if err != nil || !bindResp.OK || len(bindResp.BoundChats) != 2 {
		t.Fatalf("BindChat failed: %+v err=%v", bindResp, err)
	}
	resumedNew, err := st.ResumeSession("", "web:fresh_thread_02", "mcp-sess-B", 6, 8)
	if err != nil {
		t.Fatalf("ResumeSession by bound chat failed: %v", err)
	}
	if resumedNew.Session.ID != sid || len(resumedNew.State.Never) != 1 || len(resumedNew.RecentEvents) != 1 {
		t.Fatalf("unexpected resumed state on fresh chat: %+v", resumedNew)
	}

	// Verify token persistence across restart and rotation invalidates old token.
	oldTok := st.IngestToken()
	stReloaded := NewStore(dir)
	if !stReloaded.ValidateIngestToken(oldTok) {
		t.Fatalf("expected ingest token to persist across Store reload")
	}
	newTok, err := stReloaded.RotateIngestToken()
	if err != nil || newTok == oldTok || stReloaded.ValidateIngestToken(oldTok) || !stReloaded.ValidateIngestToken(newTok) {
		t.Fatalf("token rotation failed: old=%q new=%q err=%v", oldTok, newTok, err)
	}

	// Verify Userscript template injection
	js := RenderGeminiUserscript("http://127.0.0.1:8787", newTok)
	if !strings.Contains(js, "http://127.0.0.1:8787") || !strings.Contains(js, newTok) {
		t.Fatalf("expected rendered userscript to embed endpoint and token")
	}

	// Verify read-only GetSessionDetail does not alter MCP bindings and returns full details.
	detail, err := st.GetSessionDetail(sid, 10, 10)
	if err != nil {
		t.Fatalf("GetSessionDetail failed: %v", err)
	}
	if detail.Session.ID != sid || detail.State.Goal != "Ship reliable session recall" || len(detail.RecentTurns) < 2 || len(detail.RecentEvents) != 1 {
		t.Fatalf("unexpected detail snapshot: %+v", detail)
	}

	// Verify Markdown export includes metadata, L1 state, turns, and tool events.
	fname, md, err := st.ExportMarkdown(sid)
	if err != nil {
		t.Fatalf("ExportMarkdown failed: %v", err)
	}
	if fname != sid+".md" {
		t.Fatalf("unexpected export filename: %q", fname)
	}
	for _, want := range []string{
		"# Long Workflow",
		"Ship reliable session recall",
		"Always verify live before push",
		"Never use legacy edit model",
		"## Transcript",
		"## MCP Tool Events",
		"read_file",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("expected Markdown export to contain %q, got:\n%s", want, md)
		}
	}

	// Verify DeleteSession removes disk state, cleans index bindings, and clears MCP bindings.
	if err := st.DeleteSession(sid); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	if list := st.ListSessions("", 10); len(list) != 0 {
		t.Fatalf("expected 0 sessions after delete, got %d", len(list))
	}
	if st.Status(false).BindingCount != 0 {
		t.Fatalf("expected 0 bindings after delete, got %d", st.Status(false).BindingCount)
	}
	if _, err := st.GetSessionDetail(sid, 5, 5); err == nil {
		t.Fatalf("expected GetSessionDetail to fail after delete")
	}
	if err := st.DeleteSession(sid); err == nil {
		t.Fatalf("expected second DeleteSession to fail with not found")
	}
}
