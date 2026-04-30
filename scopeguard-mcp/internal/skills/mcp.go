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

package skills

import (
	"context"
	"fmt"
	"iter"

	"github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// URIPrefix is the URI scheme prefix used to identify skill resources.
const URIPrefix = "skill://"

const markdownMIMEType = "text/markdown"

// Entries returns the static [skills.Skill] catalog entries for [skills.Add].
func (c Catalog) Entries() []*skills.Skill {
	return c.entries
}

// Resources returns an iterator over each skill's MCP resource descriptor paired
// with its read handler.
func (c Catalog) Resources() iter.Seq2[*mcp.Resource, mcp.ResourceHandler] {
	return func(yield func(*mcp.Resource, mcp.ResourceHandler) bool) {
		for i := range c.resources {
			res := &c.resources[i]
			if !yield(res, resourceHandler(c.topics.readFile, res.Name)) {
				return
			}
		}
	}
}

func resourceHandler(readFile fileReader, name string) mcp.ResourceHandler {
	return func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		raw, err := readFile(skillPath(name))
		if err != nil {
			return nil, fmt.Errorf("skill %q: read raw: %w", name, err)
		}

		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      skillURI(name),
				MIMEType: markdownMIMEType,
				Text:     string(raw),
			}},
		}, nil
	}
}
