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

package skills_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	. "fillmore-labs.com/scopeguard/scopeguard-mcp/internal/skills"
)

const (
	sampleAlphaRaw = "---\nname: alpha\ndescription: Alpha skill.\n---\n\n# Alpha Title\nAlpha body.\n"
	sampleZetaRaw  = "---\nname: zeta\ndescription: Zeta skill.\n---\n\nBody without heading.\n"
)

func sampleMapFS() fstest.MapFS {
	return fstest.MapFS{
		"zeta/SKILL.md":  {Data: []byte(sampleZetaRaw)},
		"alpha/SKILL.md": {Data: []byte(sampleAlphaRaw)},
	}
}

type openOnlyFS struct {
	fsys fs.FS
}

func (o openOnlyFS) Open(name string) (fs.File, error) {
	return o.fsys.Open(name)
}

func TestLoadEmbedded(t *testing.T) {
	t.Parallel()

	catalog, err := Load()
	if err != nil {
		t.Fatalf("skill.Load() unexpected error: %v", err)
	}

	entries := catalog.Entries()
	if len(entries) == 0 {
		t.Fatal("skill.Load() returned 0 entries, want at least 1")
	}

	entryByURI := make(map[string]*mcpskills.Skill, len(entries))
	for _, entry := range entries {
		entryByURI[entry.URI] = entry
	}

	for res, handler := range catalog.Resources() {
		if res.Title == "" {
			t.Errorf("embedded skill %q Title is empty, want leading heading", res.Name)
		}

		readRes, err := handler(t.Context(), &mcp.ReadResourceRequest{
			Params: &mcp.ReadResourceParams{URI: res.URI},
		})
		if err != nil {
			t.Fatalf("resource handler(%q) unexpected error: %v", res.URI, err)
		}

		if got, want := len(readRes.Contents), 1; got != want {
			t.Fatalf("resource handler(%q) returned %d contents, want %d", res.URI, got, want)
		}

		entry, ok := entryByURI[res.URI]
		if !ok {
			t.Fatalf("Entries() missing %q", res.URI)
		}

		if err := mcpskills.VerifySkillMD(entry, []byte(readRes.Contents[0].Text)); err != nil {
			t.Errorf("skills.VerifySkillMD(%q) unexpected error: %v", res.URI, err)
		}
	}
}

func TestLoadFS(t *testing.T) {
	t.Parallel()

	catalog, err := LoadFS(sampleMapFS())
	if err != nil {
		t.Fatalf("skill.LoadFS(sampleMapFS()) unexpected error: %v", err)
	}

	wantResources := []mcp.Resource{
		{
			URI:         "skill://alpha/SKILL.md",
			Name:        "alpha",
			Title:       "Alpha Title",
			Description: "Alpha skill.",
			MIMEType:    "text/markdown",
			Size:        int64(len(sampleAlphaRaw)),
		},
		{
			URI:         "skill://zeta/SKILL.md",
			Name:        "zeta",
			Title:       "",
			Description: "Zeta skill.",
			MIMEType:    "text/markdown",
			Size:        int64(len(sampleZetaRaw)),
		},
	}

	wantRaw := map[string]string{
		"skill://alpha/SKILL.md": sampleAlphaRaw,
		"skill://zeta/SKILL.md":  sampleZetaRaw,
	}

	var gotResources []mcp.Resource

	for res, handler := range catalog.Resources() {
		gotResources = append(gotResources, *res)

		readRes, err := handler(t.Context(), &mcp.ReadResourceRequest{
			Params: &mcp.ReadResourceParams{URI: res.URI},
		})
		if err != nil {
			t.Fatalf("resource handler(%q) unexpected error: %v", res.URI, err)
		}

		wantContents := []*mcp.ResourceContents{{
			URI:      res.URI,
			MIMEType: "text/markdown",
			Text:     wantRaw[res.URI],
		}}
		if diff := cmp.Diff(wantContents, readRes.Contents); diff != "" {
			t.Errorf("resource handler(%q) contents mismatch (-want +got):\n%s", res.URI, diff)
		}
	}

	if diff := cmp.Diff(wantResources, gotResources); diff != "" {
		t.Errorf("Resources() mismatch (-want +got):\n%s", diff)
	}

	entries := catalog.Entries()
	if got, want := len(entries), len(wantResources); got != want {
		t.Fatalf("len(Entries()) = %d, want %d", got, want)
	}

	for _, entry := range entries {
		if err := mcpskills.VerifySkillMD(entry, []byte(wantRaw[entry.URI])); err != nil {
			t.Errorf("skills.VerifySkillMD(%q) unexpected error: %v", entry.URI, err)
		}
	}

	t.Run("plain fs.FS without ReadFileFS", func(t *testing.T) {
		t.Parallel()

		openCatalog, err := LoadFS(openOnlyFS{fsys: sampleMapFS()})
		if err != nil {
			t.Fatalf("skill.LoadFS(openOnlyFS) unexpected error: %v", err)
		}

		got, err := openCatalog.Topics().Body("alpha")
		if err != nil {
			t.Fatalf(`Topics().Body("alpha") unexpected error: %v`, err)
		}

		if want := "# Alpha Title\nAlpha body.\n"; got != want {
			t.Errorf(`Topics().Body("alpha") = %q, want %q`, got, want)
		}
	})
}

func TestLoadFSErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		fsys fstest.MapFS
	}{
		{
			name: "non-directory root entry",
			fsys: fstest.MapFS{
				"README.md": {Data: []byte("not a directory")},
			},
		},
		{
			name: "missing SKILL.md",
			fsys: fstest.MapFS{
				"alpha/other.md": {Data: []byte("wrong file")},
			},
		},
		{
			name: "frontmatter name mismatch",
			fsys: fstest.MapFS{
				"alpha/SKILL.md": {Data: []byte("---\nname: beta\ndescription: Mismatch.\n---\n\n# Alpha\n")},
			},
		},
		{
			name: "empty description",
			fsys: fstest.MapFS{
				"alpha/SKILL.md": {Data: []byte("---\nname: alpha\ndescription: \"\"\n---\n\n# Alpha\n")},
			},
		},
		{
			name: "invalid frontmatter",
			fsys: fstest.MapFS{
				"alpha/SKILL.md": {Data: []byte("# Missing frontmatter\n")},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := LoadFS(tt.fsys); err == nil {
				t.Errorf("skill.LoadFS(%s) error = nil, want non-nil", tt.name)
			}
		})
	}
}

func TestTopics(t *testing.T) {
	t.Parallel()

	catalog, err := LoadFS(sampleMapFS())
	if err != nil {
		t.Fatalf("skill.LoadFS(sampleMapFS()) unexpected error: %v", err)
	}

	topics := catalog.Topics()

	if diff := cmp.Diff([]string{"alpha", "zeta"}, topics.Names()); diff != "" {
		t.Errorf("Topics.Names() mismatch (-want +got):\n%s", diff)
	}

	gotBody, err := topics.Body("alpha")
	if err != nil {
		t.Fatalf(`Topics.Body("alpha") unexpected error: %v`, err)
	}

	if want := "# Alpha Title\nAlpha body.\n"; gotBody != want {
		t.Errorf(`Topics.Body("alpha") = %q, want %q`, gotBody, want)
	}

	if _, err := topics.Body("bogus"); !errors.Is(err, ErrNotFound) {
		t.Errorf(`Topics.Body("bogus") error = %v, want %v`, err, ErrNotFound)
	}

	var gotBodies []string

	for body, err := range topics.Bodies() {
		if err != nil {
			t.Fatalf("Topics.Bodies() unexpected error: %v", err)
		}

		gotBodies = append(gotBodies, body)
	}

	wantBodies := []string{
		"# Alpha Title\nAlpha body.\n",
		"Body without heading.\n",
	}
	if diff := cmp.Diff(wantBodies, gotBodies); diff != "" {
		t.Errorf("Topics.Bodies() mismatch (-want +got):\n%s", diff)
	}
}
