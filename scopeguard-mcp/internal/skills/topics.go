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
	"cmp"
	"errors"
	"fmt"
	"iter"
	"slices"
)

// ErrNotFound is returned when a requested skill or help topic is not in the catalog.
var ErrNotFound = errors.New("skill not found")

// Topics provides read-only runtime access to skill names and Markdown bodies.
type Topics struct {
	readFile fileReader
	entries  []topicEntry
}

type topicEntry struct {
	name       string
	bodyOffset int
}

// Names returns the topic names in sorted order.
func (t Topics) Names() []string {
	names := make([]string, len(t.entries))
	for i, entry := range t.entries {
		names[i] = entry.name
	}

	return names
}

func (t Topics) rawBody(i int) ([]byte, error) {
	entry := t.entries[i]

	raw, err := t.readFile(skillPath(entry.name))
	if err != nil {
		return nil, fmt.Errorf("skill %q: read body: %w", entry.name, err)
	}

	return raw[entry.bodyOffset:], nil
}

// Body returns the Markdown body (without YAML frontmatter) for name,
// or an error wrapping [ErrNotFound] if no such topic exists.
func (t Topics) Body(name string) (string, error) {
	i, ok := slices.BinarySearchFunc(t.entries, name, func(e topicEntry, target string) int {
		return cmp.Compare(e.name, target)
	})
	if !ok {
		return "", fmt.Errorf("skill %q: %w", name, ErrNotFound)
	}

	raw, err := t.rawBody(i)
	if err != nil {
		return "", err
	}

	return string(raw), nil
}

// Bodies returns an iterator yielding each topic's Markdown body in sorted order.
func (t Topics) Bodies() iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		for i := range t.entries {
			raw, err := t.rawBody(i)
			if err != nil {
				yield("", err)

				return
			}

			if !yield(string(raw), nil) {
				return
			}
		}
	}
}
