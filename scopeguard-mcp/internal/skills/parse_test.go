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
	"testing"

	"github.com/google/go-cmp/cmp"
	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
)

func TestParseFrontmatter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		wantFM   mcpskills.Frontmatter
		wantBody string
		wantErr  bool
	}{
		{
			name:     "lf frontmatter with blank line",
			raw:      "---\nname: demo\ndescription: Demo skill.\n---\n\n# Demo\nBody text.\n",
			wantFM:   mcpskills.Frontmatter{"name": "demo", "description": "Demo skill."},
			wantBody: "# Demo\nBody text.\n",
		},
		{
			name:     "crlf frontmatter with blank line",
			raw:      "---\r\nname: demo\r\ndescription: Demo skill.\r\n---\r\n\r\n# Demo\r\n",
			wantFM:   mcpskills.Frontmatter{"name": "demo", "description": "Demo skill."},
			wantBody: "# Demo\r\n",
		},
		{
			name:     "closing delimiter at eof",
			raw:      "---\nname: demo\ndescription: Demo skill.\n---",
			wantFM:   mcpskills.Frontmatter{"name": "demo", "description": "Demo skill."},
			wantBody: "",
		},
		{
			name: "timestamp preserved as string",
			raw:  "---\nname: demo\ndescription: Demo skill.\nmetadata:\n  updated: 2026-12-02\n---\n\n# Demo\n",
			wantFM: mcpskills.Frontmatter{
				"name":        "demo",
				"description": "Demo skill.",
				"metadata":    map[string]any{"updated": "2026-12-02"},
			},
			wantBody: "# Demo\n",
		},
		{
			name:    "missing opening delimiter",
			raw:     "# No frontmatter\n",
			wantErr: true,
		},
		{
			name:    "unclosed frontmatter",
			raw:     "---\nname: demo\ndescription: Demo skill.\n# Missing end\n",
			wantErr: true,
		},
		{
			name:    "empty frontmatter",
			raw:     "---\n---\n\n# Empty\n",
			wantErr: true,
		},
		{
			name:    "invalid yaml",
			raw:     "---\nname: [unclosed\n---\n\n# Broken\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotFM, offset, err := parseFrontmatter([]byte(tt.raw))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseFrontmatter() error = nil, want non-nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("parseFrontmatter() unexpected error: %v", err)
			}

			if diff := cmp.Diff(tt.wantFM, gotFM); diff != "" {
				t.Errorf("parseFrontmatter() frontmatter mismatch (-want +got):\n%s", diff)
			}

			if gotBody := tt.raw[offset:]; gotBody != tt.wantBody {
				t.Errorf("parseFrontmatter() body = %q, want %q", gotBody, tt.wantBody)
			}
		})
	}
}
