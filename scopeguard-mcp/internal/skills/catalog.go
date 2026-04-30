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

// Package skills loads embedded SKILL.md reference guides and adapts them for
// the MCP Skills extension, MCP resources, and the fallback help tool.
package skills

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"

	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// skillFS contains the embedded skill guides.
//
//go:embed */SKILL.md
var skillFS embed.FS

type fileReader func(name string) ([]byte, error)

func skillPath(name string) string {
	return name + "/SKILL.md"
}

func skillURI(name string) string {
	return URIPrefix + name + "/SKILL.md"
}

// Catalog holds the startup registration artifacts and runtime topics loaded
// from an [fs.FS].
type Catalog struct {
	entries   []*mcpskills.Skill
	resources []mcp.Resource
	topics    Topics
}

// Load reads, parses, and validates the embedded skill catalog.
func Load() (Catalog, error) {
	return LoadFS(skillFS)
}

// LoadFS reads, parses, validates, and sorts all */SKILL.md entries in fsys.
func LoadFS(fsys fs.FS) (Catalog, error) {
	// [fs.ReadDir] returns a list sorted by filename.
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return Catalog{}, fmt.Errorf("skill: read skills directory: %w", err)
	}

	readFile := newFileReader(fsys)
	skillEntries := make([]*mcpskills.Skill, 0, len(entries))
	resources := make([]mcp.Resource, 0, len(entries))
	topicEntries := make([]topicEntry, 0, len(entries))

	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() {
			return Catalog{}, fmt.Errorf("skill: invalid skill entry %q", name)
		}

		path := skillPath(name)

		raw, err := readFile(path)
		if err != nil {
			return Catalog{}, fmt.Errorf("skill: read %q: %w", path, err)
		}

		fm, bodyOffset, err := parseFrontmatter(raw)
		if err != nil {
			return Catalog{}, fmt.Errorf("skill: parse %q: %w", path, err)
		}

		if fm.Name() != name {
			return Catalog{}, fmt.Errorf("skill: %q frontmatter name %q does not match directory", path, fm.Name())
		}

		desc := fm.Description()
		if desc == "" {
			return Catalog{}, fmt.Errorf("skill: %q frontmatter description is empty", path)
		}

		uri := skillURI(name)
		size := int64(len(raw))

		mcpresource := &mcpskills.Resource{
			URI:    uri,
			Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(raw)),
			Size:   size,
		}

		skillEntries = append(skillEntries, &mcpskills.Skill{
			URI:         uri,
			Frontmatter: fm,
			Resources:   mcpskills.StaticResources(mcpresource),
		})

		title := extractTitle(raw[bodyOffset:])

		resources = append(resources, mcp.Resource{
			Description: desc,
			MIMEType:    markdownMIMEType,
			Name:        name,
			Size:        size,
			Title:       title,
			URI:         uri,
		})

		topicEntries = append(topicEntries, topicEntry{
			name:       name,
			bodyOffset: bodyOffset,
		})
	}

	return Catalog{
		entries:   skillEntries,
		resources: resources,
		topics: Topics{
			readFile: readFile,
			entries:  topicEntries,
		},
	}, nil
}

func newFileReader(fsys fs.FS) fileReader {
	if fsys, ok := fsys.(fs.ReadFileFS); ok {
		return fsys.ReadFile
	}

	return func(name string) ([]byte, error) {
		return fs.ReadFile(fsys, name)
	}
}

// Topics returns the lightweight runtime view for serving help topics.
func (c Catalog) Topics() Topics {
	return c.topics
}

// extractTitle returns the text of a leading "# " Markdown heading, or "" if none.
func extractTitle(body []byte) string {
	rest, ok := bytes.CutPrefix(body, []byte("# "))
	if !ok {
		return ""
	}

	if nl := bytes.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}

	return string(bytes.TrimSpace(rest))
}
