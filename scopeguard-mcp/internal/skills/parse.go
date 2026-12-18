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
	"bytes"
	"errors"
	"fmt"

	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"go.yaml.in/yaml/v3"
)

// parseFrontmatter parses leading YAML frontmatter delimited by "---" lines and
// returns the normalized frontmatter along with the byte offset of the Markdown
// body (skipping blank lines after the closing delimiter).
func parseFrontmatter(raw []byte) (mcpskills.Frontmatter, int, error) {
	var start int

	switch {
	case bytes.HasPrefix(raw, []byte("---\n")):
		start = len("---\n")
	case bytes.HasPrefix(raw, []byte("---\r\n")):
		start = len("---\r\n")
	default:
		return nil, 0, errors.New("SKILL.md must begin with YAML frontmatter")
	}

	yamlEnd := -1
	bodyOffset := len(raw)

	for pos := start; pos < len(raw); {
		nl := bytes.IndexByte(raw[pos:], '\n')

		var lineEnd, nextPos int
		if nl < 0 {
			lineEnd = len(raw)
			nextPos = len(raw)
		} else {
			lineEnd = pos + nl
			nextPos = lineEnd + 1
		}

		if line := bytes.TrimSuffix(raw[pos:lineEnd], []byte("\r")); bytes.Equal(line, []byte("---")) {
			yamlEnd = pos
			bodyOffset = nextPos

			break
		}

		if nl < 0 {
			break
		}

		pos = nextPos
	}

	if yamlEnd < 0 {
		return nil, 0, errors.New("SKILL.md frontmatter has no closing delimiter")
	}

	for bodyOffset < len(raw) && (raw[bodyOffset] == '\r' || raw[bodyOffset] == '\n') {
		bodyOffset++
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw[start:yamlEnd], &doc); err != nil {
		return nil, 0, err
	}

	preserveTimestampStrings(&doc)

	var fields map[string]any
	if err := doc.Decode(&fields); err != nil {
		return nil, 0, err
	}

	if len(fields) == 0 {
		return nil, 0, errors.New("SKILL.md frontmatter is empty")
	}

	fm := mcpskills.Frontmatter(fields)
	for key, value := range fm {
		normalized, err := normalizeYAML(value)
		if err != nil {
			return nil, 0, fmt.Errorf("frontmatter field %q: %w", key, err)
		}

		fm[key] = normalized
	}

	return fm, bodyOffset, nil
}

// preserveTimestampStrings rewrites YAML timestamp scalars to strings so
// date-only values survive JSON round-trips and match go-sdk's VerifySkillMD.
func preserveTimestampStrings(node *yaml.Node) {
	if node.Kind == yaml.ScalarNode && node.ShortTag() == "!!timestamp" {
		node.Tag = "!!str"
	}

	for _, child := range node.Content {
		preserveTimestampStrings(child)
	}
}

func normalizeYAML(value any) (any, error) {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			normalized, err := normalizeYAML(item)
			if err != nil {
				return nil, err
			}

			value[key] = normalized
		}

		return value, nil

	case map[any]any:
		result := make(map[string]any, len(value))
		for key, item := range value {
			name, ok := key.(string)
			if !ok {
				return nil, errors.New("mapping key must be a string")
			}

			normalized, err := normalizeYAML(item)
			if err != nil {
				return nil, err
			}

			result[name] = normalized
		}

		return result, nil

	case []any:
		for i, item := range value {
			normalized, err := normalizeYAML(item)
			if err != nil {
				return nil, err
			}

			value[i] = normalized
		}

		return value, nil

	default:
		return value, nil
	}
}
