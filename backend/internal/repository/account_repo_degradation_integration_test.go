//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
)

func TestAccountDegradationConcurrentAndSchedulerCache(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	cache := NewSchedulerCache(testRedis(t))
	repo := newAccountRepositoryWithSQL(client, integrationDB, cache)
	account := mustCreateAccount(t, client, &service.Account{
		Name: "scheduled-degradation", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Priority: 23, Status: service.StatusActive,
	})
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM scheduler_outbox WHERE account_id=$1`, account.ID)
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM accounts WHERE id=$1`, account.ID)
	})
	require.False(t, account.Degraded)
	require.NoError(t, cache.SetAccount(ctx, account))

	const workers = 12
	var calls errgroup.Group
	start := make(chan struct{})
	writes := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		calls.Go(func() error {
			<-start
			changed, err := repo.DegradeAccountOnce(ctx, account.ID)
			writes <- changed
			return err
		})
	}
	close(start)
	require.NoError(t, calls.Wait())
	close(writes)
	applied := 0
	for changed := range writes {
		if changed {
			applied++
		}
	}
	require.Equal(t, 1, applied)

	assertState := func(priority int, degraded bool, outboxCount int) {
		t.Helper()
		got, err := repo.GetByID(ctx, account.ID)
		require.NoError(t, err)
		require.Equal(t, priority, got.Priority)
		require.Equal(t, degraded, got.Degraded)
		snapshot, err := cache.GetAccount(ctx, account.ID)
		require.NoError(t, err)
		require.NotNil(t, snapshot)
		require.Equal(t, priority, snapshot.Priority)
		require.Equal(t, degraded, snapshot.Degraded)
		var count int
		require.NoError(t, integrationDB.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM scheduler_outbox WHERE account_id=$1 AND event_type=$2`,
			account.ID, service.SchedulerOutboxEventAccountChanged).Scan(&count))
		require.Equal(t, outboxCount, count)
	}
	assertState(33, true, 1)

	require.NoError(t, repo.ClearAccountDegradation(ctx, account.ID))
	require.NoError(t, repo.ClearAccountDegradation(ctx, account.ID))
	assertState(33, false, 2)

	changed, err := repo.DegradeAccountOnce(ctx, account.ID)
	require.NoError(t, err)
	require.True(t, changed)
	assertState(43, true, 3)
}
