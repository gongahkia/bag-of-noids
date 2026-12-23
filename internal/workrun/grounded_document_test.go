package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/attachment"
	"github.com/gongahkia/bag-of-noids/internal/document"
)

func TestGroundedDraftRendersVerifiedPDFEvidence(t *testing.T) {
	request := guidedDraftRequest(t)
	request.Objective = "Grounded draft: Read brief.pdf and create report.docx. Calculate the adoption ratio."
	request.Contract = artifact.DefaultContract("report.docx")
	pdf, _, err := document.RenderPDF(document.Spec{Title: "Quarterly review", Blocks: []document.Block{
		{Kind: "paragraph", Text: "Active seats: 96 of 120."},
		{Kind: "page_break"},
		{Kind: "paragraph", Text: "Renewal is 15 December."},
	}})
	if err != nil {
		t.Fatal(err)
	}
	request.OriginalFiles = []attachment.Original{{Name: "brief.pdf", Data: pdf}}
	if err := os.WriteFile(filepath.Join(request.SourcePath, "unselected.pdf"), pdf, 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, response string
		valid          bool
	}{
		{"verified", `{"sections":[{"heading":"Status","sources":[1,2]}],"ratio":{"source":1,"numerator":96,"denominator":120}}`, true},
		{"verified fenced", "\x60\x60\x60json\n" + `{"sections":[{"heading":"Status","sources":[1,2]}],"ratio":{"source":1,"numerator":96,"denominator":120}}` + "\n\x60\x60\x60", true},
		{"invented source", `{"sections":[{"heading":"Status","sources":[1,3]}],"ratio":{"source":1,"numerator":96,"denominator":120}}`, false},
		{"invented operand", `{"sections":[{"heading":"Status","sources":[1,2]}],"ratio":{"source":1,"numerator":98,"denominator":120}}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			request.StateDir = t.TempDir()
			calls := 0
			model := guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
				calls++
				if turn.Output == nil || turn.Output.Name != "grounded_document" || !json.Valid(turn.Output.Schema) || len(turn.Tools) != 0 {
					t.Fatalf("unexpected document model request: %+v", turn.Output)
				}
				if body := turn.Messages[0].Content; !strings.Contains(body, "input/1/brief.pdf, page 2") || strings.Contains(body, "unselected.pdf") {
					t.Fatal("document input or page scope changed")
				}
				if turn.MaxOutputTokens > 200 {
					t.Fatalf("small draft requested %d output tokens", turn.MaxOutputTokens)
				}
				return agent.Turn{Text: test.response}, nil
			})
			out, err := (Executor{Model: model}).Execute(context.Background(), request)
			expectedCalls := 2
			if test.valid {
				expectedCalls = 1
			}
			if calls != expectedCalls || (err == nil) != test.valid {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
			if !test.valid {
				if _, err := out.Work.Output.ReadRegularFile("report.docx", 64*1024); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("unverified selection created an output: %v", err)
				}
				return
			}
			got, _, err := attachment.Load(out.Work.Output, "report.docx", attachment.MaxDocumentBytes)
			if err != nil || out.Manifest.Status != artifact.Completed || !strings.Contains(string(got.Data), "96 of 120 (80%)") ||
				!strings.Contains(string(got.Data), "input/1/brief.pdf, page 2") {
				t.Fatalf("DOCX = %q, status = %v, error = %v", got.Data, out.Manifest.Status, err)
			}
		})
	}
}

func TestGroundedDraftCopiesSelectedExcerptOnce(t *testing.T) {
	source := []documentExcerpt{{ref: "source/brief.pdf, page 2", text: "Renewal is 15 December."}}
	draft := groundedDocument{Sections: []groundedSection{{Heading: "Renewal", Sources: []int{1, 1}}}}
	spec, err := renderGroundedDocument(draft, source, false)
	if err != nil || len(spec.Blocks) != 2 || spec.Blocks[1].Text != "Renewal is 15 December. [source/brief.pdf, page 2]" {
		t.Fatalf("unexpected verified brief: %+v, %v", spec, err)
	}
}

func TestGroundedDraftSkipsRepairWhenFirstAttemptUsedMostOfDeadline(t *testing.T) {
	request := guidedDraftRequest(t)
	request.Objective = "Grounded draft: Read brief.pdf and create report.docx."
	request.Contract = artifact.DefaultContract("report.docx")
	pdf, _, err := document.RenderPDF(document.Spec{Title: "Source", Blocks: []document.Block{{Kind: "paragraph", Text: "Renewal is 15 December."}}})
	if err != nil {
		t.Fatal(err)
	}
	request.OriginalFiles = []attachment.Original{{Name: "brief.pdf", Data: pdf}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	calls := 0
	model := guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
		calls++
		time.Sleep(time.Until(deadline.Add(-150 * time.Millisecond)))
		return agent.Turn{Text: `{"sections":[]}`}, nil
	})
	result, err := (Executor{Model: model}).Execute(ctx, request)
	if calls != 1 || !errors.Is(err, agent.ErrStructuredOutput) || !strings.Contains(err.Error(), "remaining time was shorter") {
		t.Fatalf("calls = %d, error = %v", calls, err)
	}
	if _, err := result.Work.Output.ReadRegularFile("report.docx", 64*1024); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unverified draft published: %v", err)
	}
}

func TestGroundedDraftLeavesLargeModelOnOrdinaryWorkUnlessRequested(t *testing.T) {
	request := Request{Objective: "Read brief.pdf and create report.docx.", Contract: artifact.DefaultContract("report.docx")}
	large := agent.ContextPolicy{Window: 131072}
	if output, _ := groundedDocumentOutput(request, large); output != "" {
		t.Fatalf("ordinary Work was routed to a grounded draft: %s", output)
	}
	if output, explicit := groundedDocumentOutput(request, agent.ContextPolicy{Window: 8192}); output != "report.docx" || explicit {
		t.Fatalf("compact draft was not admitted: %q, explicit=%t", output, explicit)
	}
	request.Objective = "Grounded draft: " + request.Objective
	if output, explicit := groundedDocumentOutput(request, large); output != "report.docx" || !explicit {
		t.Fatalf("explicit draft was not admitted: %q, explicit=%t", output, explicit)
	}
}
