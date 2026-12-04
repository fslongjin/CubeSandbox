// Copyright (c) 2026 Tencent Inc.
// SPDX-License-Identifier: Apache-2.0

package cubebox

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tencentcloud/CubeSandbox/Cubelet/pkg/utils"
)

func TestRollbackAllowsRuntimeToExitAfterTwoSeconds(t *testing.T) {
	cmd := exec.Command("sleep", "2")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	identity, err := utils.ReadProcessIdentity(cmd.Process.Pid)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	require.NoError(t, waitRollbackRuntimeGone(ctx, "graceful-runtime", sandboxRuntimeEvidence{
		identities: []utils.ProcessIdentity{identity},
	}))
	require.NoError(t, cmd.Wait(), "runtime should exit normally rather than be killed after one second")
}
