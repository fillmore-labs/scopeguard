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

package heuristics

import (
	"errors"
	"fmt"
)

var errTarget = errors.New("target")

func onlyErr() error {
	return errTarget
}

// Non-terminal short simple if-init still moves.
func nonTerminalSimple() {
	err := onlyErr() // want "Variable 'err' can be moved to tighter if scope"
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println("after")
}

// Immediate terminal if-init is skipped when terminal-init is false.
func terminalIfSkipped() {
	err := onlyErr()
	if err != nil {
		fmt.Println(err)
	}
}

// Immediate terminal switch-init is skipped when terminal-init is false.
func terminalSwitchSkipped() {
	err := onlyErr()
	switch err {
	case nil:
		fmt.Println("ok")
	default:
		fmt.Println(err)
	}
}

// Terminal for-init still moves.
func terminalForMoves() {
	i := 0 // want "Variable 'i' can be moved to tighter for scope"
	for i < 3 {
		i++
	}
}

// Intervening statement before terminal if still moves (lifetime is reduced).
func interveningBeforeTerminal() {
	x := 1 // want "Variable 'x' can be moved to tighter if scope"
	fmt.Println("between")
	if x > 0 {
		fmt.Println(x)
	}
}

// Combined declarations before terminal if still combine and move.
func combinedTerminalMoves() {
	got := len("a") // want "Variables 'got' and 'want' can be combined and moved to tighter if scope"
	want := 1
	if got != want {
		fmt.Println(got, want)
	}
}

// Wide header (> 80 bytes) is skipped for if-init.
func wideHeaderSkippedForInit() {
	veryLongVariableNameForHeaderWidthCheck := "some moderately long string literal!!"
	if veryLongVariableNameForHeaderWidthCheck != "" {
		fmt.Println(veryLongVariableNameForHeaderWidthCheck)
	}
	fmt.Println("after")
}

// But still moves into an enclosing block scope.
func wideHeaderMovesToBlock(cond bool) {
	veryLongVariableNameForHeaderWidthCheck := "some moderately long string literal!!" // want "Variable 'veryLongVariableNameForHeaderWidthCheck' can be moved to tighter block scope"
	if cond {
		if veryLongVariableNameForHeaderWidthCheck != "" {
			fmt.Println(veryLongVariableNameForHeaderWidthCheck)
		}
	}
}

// Combined header exceeding 80 bytes is skipped.
func wideCombinedSkipped() {
	firstVeryLongVariableName := "first moderately long string"
	secondVeryLongVariableName := "second moderately long string"
	if firstVeryLongVariableName != secondVeryLongVariableName {
		fmt.Println(firstVeryLongVariableName)
	}
	fmt.Println("after")
}
