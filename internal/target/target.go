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

package target

import (
	"context"
	"go/ast"
	"iter"
	"runtime/trace"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"fillmore-labs.com/scopeguard/internal/astutil"
	"fillmore-labs.com/scopeguard/internal/category"
	"fillmore-labs.com/scopeguard/internal/config"
	"fillmore-labs.com/scopeguard/internal/scope"
	"fillmore-labs.com/scopeguard/internal/usage"
)

// Stage contains configurable options for analyzing variable scope tightening.
type Stage struct {
	// The current [*analysis.Pass]
	*analysis.Pass

	// TargetScope provides context for scope adjustments and safety checks.
	scope.TargetScope

	// maxLines specifies the maximum number of lines a declaration can span to be considered for moving
	// into control flow initializers.
	maxLines int

	// maxInitLen specifies the maximum single-line header length (in bytes) for moving declarations
	// into control flow initializers. Values <= 0 disable the limit.
	maxInitLen int

	// behaviors holds layout and behavioral options.
	behaviors config.Behaviors
}

// New creates a [target.Stage].
func New(p *analysis.Pass, scopes scope.Index, maxLines, maxInitLen int, behaviors config.Behaviors) Stage {
	return Stage{
		Pass:        p,
		TargetScope: scope.NewTargetScope(scopes),
		maxLines:    maxLines,
		maxInitLen:  maxInitLen,
		behaviors:   behaviors,
	}
}

// SelectTargets determines which declarations can be moved to tighter scopes and where they should go.
//
// Returns a sorted list of move targets.
func (ts Stage) SelectTargets(ctx context.Context, cf astutil.CurrentFile, body inspector.Cursor, usageData usage.Result) []MoveTarget {
	defer trace.StartRegion(ctx, "Target").End()

	combine := ts.behaviors.Has(config.CombineDeclarations)

	in := body.Inspector()

	cm := NewManager()

	// Identify all potential move candidates
	ts.CollectCandidates(cm, body, cf, usageData.AllScopeRanges())

	// Block moves that would change variable types.
	cm.BlockMovesWithTypeChanges(usageData.AllDeclarations())

	// Calculate unused identifiers and block moves that would lose necessary type information
	unused := cm.BlockMovesLosingTypeInfo(usageData.AllDeclarations())

	// Resolve Init field conflicts (possibly by combining them)
	cm.ResolveInitFieldConflicts(in, combine)

	// Find declarations that become orphaned after other moves.
	orphanedDeclarations := cm.OrphanedDeclarations(usageData.AllDeclarations())

	// Detect moves with potential side effects before optional tagging so
	// unsafe wide moves keep MoveSideEffects instead of becoming Optional.
	cm.MarkSideEffects(ts.TypesInfo, body)

	// Tag wide and terminal init moves as optional instead of dropping them.
	cm.MarkOptionalInitMoves(in, cf, ts.maxInitLen, !ts.behaviors.Has(config.TerminalInit))

	// Convert candidates to the final sorted result
	return cm.SortedMoveTargets(unused, orphanedDeclarations)
}

// CollectCandidates iterates through all usage scopes and determines valid target nodes
// for declarations that can be moved to tighter scopes.
func (ts Stage) CollectCandidates(cm CandidateManager, body inspector.Cursor, cf astutil.CurrentFile, scopeRanges iter.Seq2[astutil.NodeIndex, usage.ScopeRange]) {
	labels := sortedLabels(body)

	in := body.Inspector()

	for decl, scopeRange := range scopeRanges {
		if !decl.Valid() {
			continue
		}

		declScope, usageScope := scopeRange.Decl, scopeRange.Usage
		if usageScope == declScope {
			continue // Cannot move, already at the innermost scope
		}

		declCursor := decl.Cursor(in)
		declNode := declCursor.Node()

		// Find the tightest scope we can move to (avoiding loops, closures)
		safeScope := ts.FindSafeScope(declScope, usageScope)
		switch safeScope {
		case nil:
			astutil.InternalError(ts.Pass, declNode, "Invalid scope calculations")
			continue

		case declScope:
			continue // No scope tightening possible
		}

		// Determine assigned identifiers and whether the declaration can be moved to an init field
		identifiers, onlyBlock := declInfo(declNode, cf, ts.maxLines)
		if identifiers == nil {
			continue // Unsupported declaration type
		}

		declPos := declNode.Pos()

		// Find the nearest label after this declaration.
		// We cannot move the declaration past it to avoid placing it inside a loop.
		labelBarrier := nextLabel(labels, declPos)

		// Find the target AST node for the move
		targetNode := ts.TargetNode(declScope, safeScope, labelBarrier, onlyBlock)
		if targetNode != nil && !onlyBlock && ts.maxInitLen > 0 && initField(targetNode) &&
			exceedsInitLen(cf, declNode, targetNode, ts.maxInitLen) {
			if blockTarget := ts.TargetNode(declScope, safeScope, labelBarrier, true); blockTarget != nil {
				targetNode = blockTarget
			}
		}

		if targetNode == nil || cf.NoLintComment(declPos) {
			continue
		}

		// Do various safety checks whether we should suppress the fix (but not the diagnostic).
		var status category.MoveStatus
		if cf.Generated() {
			status = category.MoveBlockedGenerated
		} else {
			status = SafetyCheck(ts.TypesInfo, declCursor, declScope, safeScope, identifiers)
		}

		// Create a move candidate
		m := MoveCandidate{TargetNode: targetNode, Status: status}
		cm.AddCandidate(decl, m)
	}
}

// declInfo extracts assigned identifiers and whether the move is restricted to block statements only.
func declInfo(declNode ast.Node, cf astutil.CurrentFile, maxLines int) (identifiers iter.Seq[*ast.Ident], onlyBlock bool) {
	switch n := declNode.(type) {
	case *ast.AssignStmt:
		// Short declarations can go to init fields if they're small enough.
		blockOnly := maxLines > 0 && cf.Lines(declNode) > maxLines

		// A function literal should not go into an init-field declaration.
		// The variable is a helper used for readability, not the result of an
		// action.
		//
		// Immediate invocation (`x := func() {...}()`) is unaffected.
		if !blockOnly {
			for _, rhs := range n.Rhs {
				if _, ok := ast.Unparen(rhs).(*ast.FuncLit); ok {
					blockOnly = true
					break
				}
			}
		}

		return astutil.AllAssigned(n), blockOnly

	case *ast.DeclStmt:
		// var declarations can only go to block statements (not init fields)
		return astutil.AllDeclared(n), true

	default:
		// Unsupported declaration type
		return nil, false
	}
}

func exceedsInitLen(cf astutil.CurrentFile, declNode, targetNode ast.Node, maxInitLen int) bool {
	if maxInitLen <= 0 || cf.Lines(declNode) > 1 {
		return false
	}

	width, multiline := initHeaderLen(cf, cf.Span(declNode), targetNode)

	return multiline || width > maxInitLen
}

func initHeaderLen(cf astutil.CurrentFile, initLen int, targetNode ast.Node) (int, bool) {
	switch n := targetNode.(type) {
	case *ast.IfStmt:
		if cf.Lines(n.Cond) > 1 {
			return 0, true
		}

		return len("if ") + initLen + len("; ") + cf.Span(n.Cond), false

	case *ast.SwitchStmt:
		if n.Tag == nil {
			return len("switch ") + initLen + len(";"), false
		}

		if cf.Lines(n.Tag) > 1 {
			return 0, true
		}

		return len("switch ") + initLen + len("; ") + cf.Span(n.Tag), false

	case *ast.TypeSwitchStmt:
		if cf.Lines(n.Assign) > 1 {
			return 0, true
		}

		return len("switch ") + initLen + len("; ") + cf.Span(n.Assign), false

	case *ast.ForStmt:
		if (n.Cond != nil && cf.Lines(n.Cond) > 1) || (n.Post != nil && cf.Lines(n.Post) > 1) {
			return 0, true
		}

		return len("for ") + initLen + len("; ") + cf.Span(n.Cond) + len("; ") + cf.Span(n.Post), false

	default:
		return 0, false
	}
}

// MarkOptionalInitMoves tags movable candidates that exceed maxInitLen or target
// an immediately following terminal if/switch initializer as optional.
func (cm CandidateManager) MarkOptionalInitMoves(in *inspector.Inspector, cf astutil.CurrentFile, maxInitLen int, markTerminal bool) {
	for decl, m := range cm.candidates {
		if m.Status != category.MoveAllowed {
			continue
		}

		if maxInitLen > 0 && initField(m.TargetNode) && exceedsCandidateInitLen(in, cf, decl, m, maxInitLen) {
			m.Status = category.MoveWideInit
			cm.candidates[decl] = m

			continue
		}

		if markTerminal && len(m.AbsorbedDecls) == 0 && isTerminalInitMove(decl.Cursor(in), m.TargetNode) {
			m.Status = category.MoveTerminal
			cm.candidates[decl] = m
		}
	}
}

func exceedsCandidateInitLen(in *inspector.Inspector, cf astutil.CurrentFile, decl astutil.NodeIndex, m MoveCandidate, maxInitLen int) bool {
	if len(m.AbsorbedDecls) == 0 {
		return exceedsInitLen(cf, decl.Node(in), m.TargetNode, maxInitLen)
	}

	return exceedsCombinedInitLen(in, cf, decl, m.AbsorbedDecls, m.TargetNode, maxInitLen)
}

func isTerminalInitMove(declCursor inspector.Cursor, targetNode ast.Node) bool {
	switch targetNode.(type) {
	case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
	default:
		return false
	}

	next, ok := declCursor.NextSibling()
	if !ok || next.Node() != targetNode {
		return false
	}

	_, hasAfter := next.NextSibling()

	return !hasAfter
}
