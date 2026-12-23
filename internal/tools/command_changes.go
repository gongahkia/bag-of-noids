package tools

import (
	"context"

	"github.com/gongahkia/bag-of-noids/internal/workchange"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

func runObservedCommand(ctx context.Context, root workspace.Root, policy CommandPolicy, argv []string, op *workchange.Operation) (CommandResult, error) {
	var before workchange.Snapshot
	exclusive := func() bool { return policy.CompetingWrites == nil || !policy.CompetingWrites() }
	if op != nil && exclusive() {
		before = workchange.Checkout(ctx, root)
	}
	op.Executing()
	result, err := runWorktreeCommand(ctx, root, policy, argv, op)
	if op != nil {
		var changes []workchange.Change
		var omitted bool
		var command *workchange.Command
		if err == nil {
			command = &workchange.Command{ExitCode: &result.ExitCode, Output: result.Output, Truncated: result.Truncated, TimedOut: result.TimedOut}
			if ctx.Err() == nil && result.ExitCode == 0 && !result.TimedOut {
				if before != nil && exclusive() {
					changes, omitted = workchange.Compare(before, workchange.Checkout(ctx, root), "")
				} else {
					omitted = true
				}
			}
		}
		op.Finish(ctx, changes, command, omitted, err)
	}
	return result, err
}
