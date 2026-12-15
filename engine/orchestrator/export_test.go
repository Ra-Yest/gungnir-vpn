package orchestrator

import "context"

// SetCoreStartedPostHooksForTest installs test-only callbacks around posting onCoreStarted.
func (a *Actor) SetCoreStartedPostHooksForTest(before, after func(gen uint64)) {
	a.testHooks.beforePostCoreStarted = before
	a.testHooks.afterPostCoreStarted = after
}

// SetBetweenCleanupStopsHookForTest installs a test-only callback between runner stop and zapret stop in cleanupUnownedLaunch.
func (a *Actor) SetBetweenCleanupStopsHookForTest(fn func(launchID uint64)) {
	a.testHooks.betweenCleanupStops = fn
}

// SetAfterCleanupUnownedHookForTest installs a test-only callback after cleanupUnownedLaunch completes.
func (a *Actor) SetAfterCleanupUnownedHookForTest(fn func(launchID uint64)) {
	a.testHooks.afterCleanupUnowned = fn
}

// BlockActorForTest runs a blocking closure on the actor loop until gate closes, allowing tests
// to queue concurrent cmdCh and timer events deterministically.
func (a *Actor) BlockActorForTest(ctx context.Context, entered chan<- struct{}, gate <-chan struct{}) error {
	return a.do(ctx, func(_ *actorState) {
		if entered != nil {
			close(entered)
		}
		<-gate
	})
}
