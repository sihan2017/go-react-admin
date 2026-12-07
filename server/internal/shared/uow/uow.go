package uow

import (
	"context"

	"gorm.io/gorm"
)

// UnitOfWork executes a function inside a single database transaction.
type UnitOfWork interface {
	WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

type txKey struct{}

type txState struct {
	db          *gorm.DB
	afterCommit []func(context.Context)
}

// GormUnitOfWork implements UnitOfWork using GORM transactions stored in context.
type GormUnitOfWork struct {
	db *gorm.DB
}

func NewGormUnitOfWork(db *gorm.DB) *GormUnitOfWork {
	return &GormUnitOfWork{db: db}
}

func (u *GormUnitOfWork) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if existing, ok := ctx.Value(txKey{}).(*txState); ok && existing != nil {
		return fn(ctx)
	}
	state := &txState{}
	if err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		state.db = tx
		txCtx := context.WithValue(ctx, txKey{}, state)
		return fn(txCtx)
	}); err != nil {
		return err
	}
	// A committed operation must not be reported as rolled back because its
	// best-effort wake-up failed. The durable outbox remains available to the
	// recovery worker; request cancellation must not suppress this wake-up.
	callbackCtx := context.WithoutCancel(ctx)
	for _, callback := range state.afterCommit {
		callback(callbackCtx)
	}
	return nil
}

// AfterCommit runs fn after the surrounding transaction commits. Outside a
// transaction it runs immediately. Callbacks do not return errors to the
// already-committed operation; they must leave durable recovery state first.
func AfterCommit(ctx context.Context, fn func(context.Context)) {
	if state, ok := ctx.Value(txKey{}).(*txState); ok && state != nil {
		state.afterCommit = append(state.afterCommit, fn)
		return
	}
	fn(context.WithoutCancel(ctx))
}

// DBFromContext returns the active transaction *gorm.DB if inside WithinTx, otherwise fallback.
func DBFromContext(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if state, ok := ctx.Value(txKey{}).(*txState); ok && state != nil && state.db != nil {
		return state.db.WithContext(ctx)
	}
	return fallback.WithContext(ctx)
}
