package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

// stage is a table in the order in which transactions lock them (D55).
type stage int

const (
	atEvents stage = iota + 1
	atChannels
	atDeliveries
	atCounters
	atAddresses
	atConsents
	atCampaigns
	atSendChain
	atJobs
)

type channelKey struct {
	campaign domain.CampaignID
	channel  domain.Channel
}

// transaction implements delivery.Tx. It remembers what the steps still owe.
type transaction struct {
	pgx.Tx

	jobs    *river.Jobs
	reports []func() // of the flows that do not use delivery.Tx yet

	reached   stage
	broken    error
	unsettled map[channelKey]int         // people saved, their channel not yet
	closed    map[domain.CampaignID]bool // a channel was closed, the campaign not looked at yet
}

func (tx *transaction) afterCommit(report func()) { tx.reports = append(tx.reports, report) }

var errLockOrder = errors.New("postgres: step breaks the lock order")

// enter refuses a lock that another transaction may take in the opposite order. The transaction is lost
// then, even if the caller ignores the error.
func (tx *transaction) enter(next stage) error {
	if next < tx.reached {
		tx.broken = fmt.Errorf("%w: stage %d after %d", errLockOrder, next, tx.reached)
		return tx.broken
	}
	tx.reached = next
	return nil
}

// check runs before the commit.
func (tx *transaction) check() error {
	switch {
	case tx.broken != nil:
		return tx.broken
	case len(tx.unsettled) > 0:
		return errors.New("postgres: deliveries were saved without their channel")
	case len(tx.closed) > 0:
		return errors.New("postgres: a channel was closed without a look at its campaign")
	}
	return nil
}

// Transact implements delivery.Transactor.
func (db *DB) Transact(ctx context.Context, steps func(delivery.Tx) error) error {
	return db.inTx(ctx, func(tx *transaction) error {
		if err := steps(tx); err != nil {
			return err
		}
		return tx.check()
	})
}

// inTx commits only when run succeeds.
func (db *DB) inTx(ctx context.Context, run func(*transaction) error) error {
	tx := transaction{jobs: db.jobs, unsettled: map[channelKey]int{}, closed: map[domain.CampaignID]bool{}}
	err := pgx.BeginFunc(ctx, db.pool, func(raw pgx.Tx) error {
		tx.Tx = raw
		return run(&tx)
	})
	if err != nil {
		return err
	}
	for _, report := range tx.reports {
		report()
	}
	return nil
}
