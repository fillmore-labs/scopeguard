// Copyright 2025-2026 Oliver Eikemeier. All Rights Reserved.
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

package analyzer_test

import (
	"bytes"
	"cmp"
	"errors"
	"flag"
	"go/ast"
	"go/format"
	"go/token"
	"os"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	. "fillmore-labs.com/scopeguard/analyzer"
	"fillmore-labs.com/scopeguard/internal/run"
	"fillmore-labs.com/scopeguard/internal/set"
	"fillmore-labs.com/scopeguard/internal/typeutil"
)

var update = flag.Bool("update", false, "update .golden files")

func TestAnalyzer(t *testing.T) {
	t.Parallel()

	testdata := analysistest.TestData()

	allInitMoves := Join(WithMaxInitLen(-1), WithTerminalInit(true))

	tests := [...]struct {
		name    string
		options Option
		dir     string
		fix     bool
	}{
		{
			name:    "Default",
			dir:     "./a",
			options: Join(allInitMoves, WithUnsafe(true), WithGenerated(true), WithMaxLines(5), WithRename(false)),
			fix:     true,
		},
		{
			name:    "NoFix",
			dir:     "./nofix",
			options: allInitMoves,
		},
		{
			name:    "Safe",
			dir:     "./safe",
			options: Join(allInitMoves, WithUnsafeDiagnostics(false), WithCombine(false)),
			fix:     true,
		},
		{
			name:    "Combine",
			dir:     "./combine",
			options: Join(allInitMoves, WithCombine(true)),
			fix:     true,
		},
		{
			name:    "Shadow",
			dir:     "./shadow",
			options: Join(WithScope(false), WithNestedAssign(false), WithRename(false)),
			fix:     true,
		},
		{
			name:    "Rename",
			dir:     "./rename",
			options: Join(WithScope(false), WithNestedAssign(false), WithRename(true), WithRenames(typeutil.RenameMap{{Name: "renameSecondNamed"}: {"r": {"s"}}})),
			fix:     true,
		},
		{
			name:    "RenameOnly",
			dir:     "./renameonly",
			options: Join(WithScope(false), WithNestedAssign(false), WithRename(false), WithRenames(typeutil.RenameMap{{Name: "renameSecondNamed"}: {"x": {"y"}}})),
			fix:     true,
		},
		{
			name:    "Filter",
			dir:     "./filter",
			options: Join(allInitMoves, WithFunctions(typeutil.LocalFuncName{Receiver: "a", Name: "A"})),
			fix:     true,
		},
		{
			name:    "Unsafe",
			dir:     "./unsafe",
			options: Join(allInitMoves, WithUnsafe(true)),
			fix:     true,
		},
		{
			name:    "Inert",
			dir:     "./inert",
			options: allInitMoves,
			fix:     true,
		},
		{
			name: "Heuristics",
			dir:  "./heuristics",
			fix:  true,
		},
		{
			name:    "HeuristicsAll",
			dir:     "./heuristics_all",
			options: allInitMoves,
			fix:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, err := New(tt.options)
			if err != nil {
				t.Fatal(err)
			}

			switch {
			case tt.fix && *update:
				updateGoldenFiles(t, testdata, a, tt.dir)
			case tt.fix:
				analysistest.RunWithSuggestedFixes(t, testdata, a, tt.dir)
			default:
				analysistest.Run(t, testdata, a, tt.dir)
			}
		})
	}
}

func TestUnmatchedFilter(t *testing.T) {
	t.Parallel()

	testdata := analysistest.TestData()

	matchedFunc := typeutil.LocalFuncName{Receiver: "a", Name: "A"}
	unmatchedFunc := typeutil.LocalFuncName{Name: "Func"}

	functions := []typeutil.LocalFuncName{matchedFunc, unmatchedFunc}

	a, err := New(
		WithMaxInitLen(-1), WithTerminalInit(true),
		WithFunctions(functions...),
	)
	if err != nil {
		t.Fatal(err)
	}

	results := analysistest.Run(t, testdata, a, "./filter")

	processed := set.Of[typeutil.LocalFuncName]()

	for _, r := range results {
		for _, p := range r.Result.(run.Result).Processed {
			processed.Insert(p.Name)
		}
	}

	if !processed.Contains(matchedFunc) {
		t.Errorf("Expected %s to be processed", matchedFunc)
	}

	if processed.Contains(unmatchedFunc) {
		t.Errorf("Expected %s to not be processed", unmatchedFunc)
	}
}

type byteEdit struct {
	start int
	end   int
	text  []byte
}

func updateGoldenFiles(t *testing.T, testdata string, a *analysis.Analyzer, dir string) {
	t.Helper()

	results := analysistest.Run(t, testdata, a, dir)
	for _, result := range results {
		generated := make(map[*token.File]bool, len(result.Pass.Files))
		for _, f := range result.Pass.Files {
			tf := result.Pass.Fset.File(f.Pos())
			if _, seen := generated[tf]; !seen {
				generated[tf] = ast.IsGenerated(f)
			}
		}

		editsByFile := collectFileEdits(result, generated)

		for _, f := range result.Pass.Files {
			filename := result.Pass.Fset.File(f.Pos()).Name()
			writeGoldenFile(t, filename, editsByFile[filename])
		}
	}
}

func collectFileEdits(result *analysistest.Result, generated map[*token.File]bool) map[string][]byteEdit {
	editsByFile := make(map[string][]byteEdit)

	for _, diag := range result.Diagnostics {
	fixLoop:
		for _, fix := range diag.SuggestedFixes {
			for _, edit := range fix.TextEdits {
				if generated[result.Pass.Fset.File(edit.Pos)] {
					continue fixLoop
				}
			}

			for _, edit := range fix.TextEdits {
				tf := result.Pass.Fset.File(edit.Pos)
				editsByFile[tf.Name()] = append(editsByFile[tf.Name()], byteEdit{
					start: tf.Offset(edit.Pos),
					end:   tf.Offset(edit.End),
					text:  edit.NewText,
				})
			}
		}
	}

	return editsByFile
}

func writeGoldenFile(t *testing.T, filename string, edits []byteEdit) {
	t.Helper()

	golden := filename + ".golden"

	if len(edits) == 0 {
		removeIfExists(t, golden)

		return
	}

	slices.SortFunc(edits, func(a, b byteEdit) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.end, b.end))
	})

	original, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("read %s: %v", filename, err)
	}

	var buf bytes.Buffer

	pos := 0
	for _, e := range edits {
		if e.start < pos || e.end < e.start || e.end > len(original) {
			t.Fatalf("invalid or overlapping edit [%d:%d] at %d in %s", e.start, e.end, pos, filename)
		}

		buf.Write(original[pos:e.start])
		buf.Write(e.text)
		pos = e.end
	}

	buf.Write(original[pos:])

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		t.Fatalf("format %s: %v\n%s", filename, err, buf.String())
	}

	if formattedOrig, err := format.Source(original); err == nil && bytes.Equal(formatted, formattedOrig) {
		removeIfExists(t, golden)

		return
	}

	if err := os.WriteFile(golden, formatted, 0o600); err != nil {
		t.Fatalf("write %s: %v", golden, err)
	}
}

func removeIfExists(t *testing.T, path string) {
	t.Helper()

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("remove %s: %v", path, err)
	}
}
