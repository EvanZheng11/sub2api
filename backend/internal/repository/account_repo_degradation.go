package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.AccountDegradationRepository = (*accountRepository)(nil)

const accountDegradationOutbox = `
	INSERT INTO scheduler_outbox (event_type, account_id)
	SELECT $2, id FROM updated
`

func (r *accountRepository) DegradeAccountOnce(ctx context.Context, id int64) (bool, error) {
	// 同一账号的多个计划可能并发命中，由数据库行条件决定唯一写入者。
	return r.updateAccountDegradation(ctx, id, `
		WITH updated AS (
			UPDATE accounts SET degraded = TRUE, priority = priority + 10, updated_at = NOW()
			WHERE id = $1 AND deleted_at IS NULL AND NOT degraded
			RETURNING id
		)
	`+accountDegradationOutbox)
}

func (r *accountRepository) ClearAccountDegradation(ctx context.Context, id int64) error {
	_, err := r.updateAccountDegradation(ctx, id, `
		WITH updated AS (
			UPDATE accounts SET degraded = FALSE, updated_at = NOW()
			WHERE id = $1 AND deleted_at IS NULL AND degraded
			RETURNING id
		)
	`+accountDegradationOutbox)
	return err
}

func (r *accountRepository) updateAccountDegradation(ctx context.Context, id int64, query string) (bool, error) {
	result, err := r.sql.ExecContext(ctx, query, id, service.SchedulerOutboxEventAccountChanged)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		return false, err
	}
	r.syncSchedulerAccountSnapshotDetached(ctx, id)
	return true, nil
}
