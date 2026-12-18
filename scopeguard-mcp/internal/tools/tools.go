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
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/mcputil"
	"fillmore-labs.com/scopeguard/scopeguard-mcp/internal/skills"
)

// Register registers the MCP tools, skills, and resources for ScopeGuard.
func Register(server *mcp.Server, inlineResources bool) error {
	catalog, err := skills.Load()
	if err != nil {
		return err
	}

	state := &mcputil.ServerState{InlineResources: inlineResources}

	mcputil.RegisterDiffStore(server, state)

	if err := registerAnalyzeTool(server); err != nil {
		return err
	}

	if err := registerScopeTool(server, state); err != nil {
		return err
	}

	if err := registerShadowTool(server, state); err != nil {
		return err
	}

	if err := registerSkills(server, catalog); err != nil {
		return err
	}

	if err := registerHelpTool(server, catalog.Topics()); err != nil {
		return err
	}

	return nil
}
