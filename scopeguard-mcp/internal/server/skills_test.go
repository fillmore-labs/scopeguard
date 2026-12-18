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
	"testing"

	"github.com/google/go-cmp/cmp"
	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/server"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/skills"
)

func skillsClientSession(tb testing.TB, s *mcp.Server) (*mcp.ClientSession, func()) {
	tb.Helper()

	in, out := mcp.NewInMemoryTransports()

	session, err := s.Connect(tb.Context(), in, nil)
	if err != nil {
		tb.Fatal("Can't create server session", err)
	}

	log := testLogger(tb, slog.LevelDebug)
	client := mcp.NewClient(&mcp.Implementation{}, &mcp.ClientOptions{Logger: log})

	if err := mcpskills.AddMethods(client); err != nil {
		tb.Fatal("Can't register skills methods", err)
	}

	cs, err := client.Connect(tb.Context(), out, nil)
	if err != nil {
		tb.Fatal("Can't create client session", err)
	}

	cleanup := func() {
		if err := cs.Close(); err != nil {
			tb.Error("failed to close the client connection", err)
		}

		if err := session.Close(); err != nil {
			tb.Error("failed to close the server connection", err)
		}
	}

	return cs, cleanup
}

func TestSkillsExtension(t *testing.T) {
	t.Parallel()

	log := testLogger(t, slog.LevelDebug)

	s, err := server.NewMCPServer(log, true)
	if err != nil {
		t.Fatal(err)
	}

	cs, cleanup := skillsClientSession(t, s)
	defer cleanup()

	init := cs.InitializeResult()
	if init == nil || init.Capabilities == nil {
		t.Fatal("InitializeResult() missing capabilities")
	}

	if _, ok := init.Capabilities.Extensions[mcpskills.ExtensionID]; !ok {
		t.Fatalf("Capabilities.Extensions missing %q", mcpskills.ExtensionID)
	}

	catalog, err := skills.Load()
	if err != nil {
		t.Fatalf("skill.Load() unexpected error: %v", err)
	}

	wantURIs := make([]string, 0, len(catalog.Entries()))

	for _, entry := range catalog.Entries() {
		wantURIs = append(wantURIs, entry.URI)
	}

	var listedURIs []string

	for entry, err := range mcpskills.List(t.Context(), cs, nil, nil) {
		if err != nil {
			t.Fatalf("skills.List() error: %v", err)
		}

		listedURIs = append(listedURIs, entry.URI)

		got, err := mcpskills.Get(t.Context(), cs, &mcpskills.GetSkillParams{URI: entry.URI})
		if err != nil {
			t.Fatalf("skills.Get(%q) error: %v", entry.URI, err)
		}

		if got.Skill == nil || got.Skill.URI != entry.URI {
			t.Fatalf("skills.Get(%q) returned %+v", entry.URI, got.Skill)
		}

		res, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: entry.URI})
		if err != nil {
			t.Fatalf("ReadResource(%q) error: %v", entry.URI, err)
		}

		if len(res.Contents) != 1 || res.Contents[0] == nil {
			t.Fatalf("ReadResource(%q) returned %d contents, want 1", entry.URI, len(res.Contents))
		}

		if err := mcpskills.VerifySkillMD(got.Skill, []byte(res.Contents[0].Text)); err != nil {
			t.Errorf("VerifySkillMD(%q) error: %v", entry.URI, err)
		}
	}

	if diff := cmp.Diff(wantURIs, listedURIs); diff != "" {
		t.Errorf("skills.List() URIs mismatch (-want +got):\n%s", diff)
	}

	var resourceURIs []string

	for r, err := range cs.Resources(t.Context(), nil) {
		if err != nil {
			t.Fatalf("Resources() error: %v", err)
		}

		resourceURIs = append(resourceURIs, r.URI)

		if r.MIMEType != "text/markdown" {
			t.Errorf("resource %q MIMEType = %q, want %q", r.URI, r.MIMEType, "text/markdown")
		}

		if r.Title == "" {
			t.Errorf("resource %q Title is empty", r.URI)
		}

		if r.Description == "" {
			t.Errorf("resource %q Description is empty", r.URI)
		}
	}

	if diff := cmp.Diff(wantURIs, resourceURIs); diff != "" {
		t.Errorf("Resources() URIs mismatch (-want +got):\n%s", diff)
	}

	if _, err := mcpskills.Get(t.Context(), cs, &mcpskills.GetSkillParams{URI: "skill://nonexistent/SKILL.md"}); err == nil {
		t.Error("skills.Get(nonexistent) error = nil, want non-nil")
	}

	if _, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: "help:///naming"}); err == nil {
		t.Error("ReadResource(\"help:///naming\") error = nil, want non-nil")
	}
}
