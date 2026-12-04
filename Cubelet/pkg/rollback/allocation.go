// Copyright (c) 2026 Tencent Inc.
// SPDX-License-Identifier: Apache-2.0

package rollback

import "fmt"

// AllocationState distinguishes legacy intents from explicitly untouched ones.
// Keep the existing JSON boolean representation so old journals remain readable.
type AllocationState uint8

const (
	AllocationUnknown AllocationState = iota
	AllocationNotStarted
	AllocationStarted
)

func (s AllocationState) MarshalJSON() ([]byte, error) {
	switch s {
	case AllocationUnknown:
		return []byte("null"), nil
	case AllocationNotStarted:
		return []byte("false"), nil
	case AllocationStarted:
		return []byte("true"), nil
	default:
		return nil, fmt.Errorf("invalid allocation state %d", s)
	}
}

func (s *AllocationState) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "null":
		*s = AllocationUnknown
	case "false":
		*s = AllocationNotStarted
	case "true":
		*s = AllocationStarted
	default:
		return fmt.Errorf("invalid allocation state %s", data)
	}
	return nil
}
