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

package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/guidance"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/mcputil"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/skills"
)

// registerHelpTool registers the "help" tool backed by topics.
func registerHelpTool(server *mcp.Server, topics skills.Topics) error {
	tool := &mcp.Tool{
		Name:        guidance.HelpToolName,
		Title:       "Help",
		Description: "Retrieve ScopeGuard help and reference material.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}

	overrides := HelpSchemaOverrides(topics)

	c := HelpContext{topics: topics}

	handler, err := mcputil.WrapStringTool(tool, c.Help, overrides)
	if err != nil {
		return err
	}

	server.AddTool(tool, handler)

	return nil
}

// HelpContext holds the skill topics used to serve the help tool.
type HelpContext struct {
	topics skills.Topics
}

// HelpTopic is a help topic.
type HelpTopic string

// HelpArgs are the input arguments of the [HelpContext.Help] tool.
type HelpArgs struct {
	Topic HelpTopic `json:"topic,omitempty" jsonschema:"Help topic to retrieve. Omit to retrieve all topics concatenated."`
}

// Help is an MCP tool that returns ScopeGuard reference material for a single
// topic, or all topics concatenated when topic is omitted.
func (c HelpContext) Help(_ context.Context, _ *mcp.CallToolRequest, args HelpArgs) (string, []mcp.Content, error) {
	topic := string(args.Topic)
	if topic == "" {
		text, err := c.readAllTopics()
		if err != nil {
			return "", nil, err
		}

		return text, nil, nil
	}

	text, err := c.topics.Body(topic)
	if errors.Is(err, skills.ErrNotFound) {
		return "", nil, fmt.Errorf("unknown help topic %q; valid topics: %s", topic, strings.Join(c.topics.Names(), ", "))
	}

	if err != nil {
		return "", nil, err
	}

	return text, nil, nil
}

func (c HelpContext) readAllTopics() (string, error) {
	var b strings.Builder

	for body, err := range c.topics.Bodies() {
		if err != nil {
			return "", err
		}

		if b.Len() > 0 {
			b.WriteString("\n\n")
		}

		b.WriteString(body)
	}

	return b.String(), nil
}
