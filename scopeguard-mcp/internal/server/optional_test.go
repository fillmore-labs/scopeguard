// Copyright 2026 Oliver Eikemeier. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fillmore-labs.com/scopeguard/internal/config"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/engine"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/guidance"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/server"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/tools"
)

const optionalSampleGo = `package optional

import "fmt"

func onlyErr() error {
	return nil
}

func safeMove() {
	x := 1
	if true {
		fmt.Println(x)
	}
}

func terminalMove() {
	err := onlyErr()
	if err != nil {
		fmt.Println(err)
	}
}

func wideMove() {
	veryLongVariableNameForHeaderWidthCheck := "some moderately long string literal!!"
	if veryLongVariableNameForHeaderWidthCheck != "" {
		fmt.Println(veryLongVariableNameForHeaderWidthCheck)
	}
	fmt.Println("after")
}
`

func TestOptionalSafetyTier(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test/optional\n\ngo 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "optional.go"), []byte(optionalSampleGo), 0o600); err != nil {
		t.Fatal(err)
	}

	log := testLogger(t, slog.LevelDebug)

	s, err := server.NewMCPServer(log, true)
	if err != nil {
		t.Fatal(err)
	}

	cs, cleanup := clientSession(t, s)
	defer cleanup()

	// 1. Analyze surfaces safe + optional issues by default.
	analyzeRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      guidance.AnalyzeToolName,
		Arguments: tools.AnalyzeArgs{Args: engine.Args{Dir: dir}},
	})
	if err != nil {
		t.Fatalf("analyze returned error: %v", err)
	}

	_, analyzeOut, err := resultAs[*tools.AnalyzeResult](analyzeRes)
	if err != nil {
		t.Fatalf("analyze invalid structured content: %v", err)
	}

	if got, want := analyzeOut.Summary.BySafety[config.Safe], 1; got != want {
		t.Fatalf("analyze safe count = %d, want %d", got, want)
	}

	if got, want := analyzeOut.Summary.BySafety[config.Optional], 2; got != want {
		t.Fatalf("analyze optional count = %d, want %d", got, want)
	}

	// 2. apply_safe applies only the safe fix and leaves optional fixes unapplied with diffs.
	applySafeRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name: guidance.ScopeToolName,
		Arguments: tools.ScopeArgs{
			Args: engine.Args{Dir: dir},
			Mode: engine.ProcessApplySafe,
		},
	})
	if err != nil {
		t.Fatalf("scope(apply_safe) returned error: %v", err)
	}

	_, applySafeOut, err := resultAs[tools.ScopeResult](applySafeRes)
	if err != nil {
		t.Fatalf("scope(apply_safe) invalid structured content: %v", err)
	}

	if got, want := applySafeOut.Summary.Applied, 1; got != want {
		t.Fatalf("scope(apply_safe) applied = %d, want %d", got, want)
	}

	var optionalCount int

	for _, e := range applySafeOut.Edits {
		if e.Safety == config.Optional {
			if e.Applied {
				t.Errorf("optional edit %s was auto-applied by apply_safe", e.ID)
			}

			if e.Reason == "" || e.Diff == "" {
				t.Errorf("optional edit %s missing reason or diff", e.ID)
			}

			optionalCount++
		}
	}

	if optionalCount != 2 {
		t.Fatalf("got %d optional edits, want 2", optionalCount)
	}

	// 3. Re-analyzing shows only optional issues remain, with optional guidance.
	recheckRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      guidance.AnalyzeToolName,
		Arguments: tools.AnalyzeArgs{Args: engine.Args{Dir: dir}},
	})
	if err != nil {
		t.Fatalf("re-analyze returned error: %v", err)
	}

	_, recheckOut, err := resultAs[*tools.AnalyzeResult](recheckRes)
	if err != nil {
		t.Fatalf("re-analyze invalid structured content: %v", err)
	}

	if recheckOut.Summary.Total != 2 || recheckOut.Summary.BySafety[config.Optional] != 2 {
		t.Fatalf("re-analyze summary = %+v, want 2 optional issues", recheckOut.Summary)
	}

	if !strings.Contains(recheckOut.NextStep.Recommendation, "optional") {
		t.Errorf("re-analyze recommendation = %q, want mention of optional", recheckOut.NextStep.Recommendation)
	}

	// 4. Preview updated IDs after apply_safe shifted lines, then explicitly apply them.
	previewRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      guidance.ScopeToolName,
		Arguments: tools.ScopeArgs{Args: engine.Args{Dir: dir}},
	})
	if err != nil {
		t.Fatalf("scope(preview) returned error: %v", err)
	}

	_, previewOut, err := resultAs[tools.ScopeResult](previewRes)
	if err != nil {
		t.Fatalf("scope(preview) invalid structured content: %v", err)
	}

	optionalIDs := make([]engine.EditID, 0, len(previewOut.Edits))
	for _, e := range previewOut.Edits {
		if e.Safety == config.Optional {
			optionalIDs = append(optionalIDs, e.ID)
		}
	}

	if len(optionalIDs) != 2 {
		t.Fatalf("preview got %d optional edits, want 2", len(optionalIDs))
	}

	applyOptRes, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name: guidance.ScopeToolName,
		Arguments: tools.ScopeArgs{
			Args:  engine.Args{Dir: dir},
			Mode:  engine.ProcessApply,
			Apply: optionalIDs,
		},
	})
	if err != nil {
		t.Fatalf("scope(apply optional) returned error: %v", err)
	}

	_, applyOptOut, err := resultAs[tools.ScopeResult](applyOptRes)
	if err != nil {
		t.Fatalf("scope(apply optional) invalid structured content: %v", err)
	}

	if got, want := applyOptOut.Summary.Applied, 2; got != want {
		t.Fatalf("scope(apply optional) applied = %d, want %d", got, want)
	}

	if slices.ContainsFunc(applyOptOut.Edits, func(e tools.ScopeEdit) bool { return !e.Applied }) {
		t.Errorf("expected all optional edits to be applied: %+v", applyOptOut.Edits)
	}
}
