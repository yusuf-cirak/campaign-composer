package test

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

// A use case that breaks a rule of the transaction must not leave anything behind.
func TestTransact_RefusesStepsThatBreakItsRules(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Seeded, noWorker: true})
	id := campaignID(t, s.addCampaign(people{domain.Email: 1}))
	batch := domain.NewBatchID()
	testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'sending', batch_id = $1", batch)
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'sending'")
	waiting := campaignID(t, s.addCampaign(people{domain.Email: 1}))

	// accept does the first half of a turn correctly, up to the change of the counters.
	accept := func(ctx context.Context, tx delivery.Tx) (ch domain.CampaignChannel, before, after []domain.Delivery, err error) {
		if ch, err = tx.LockChannel(ctx, id, domain.Email); err != nil {
			return ch, nil, nil, err
		}
		if before, err = tx.LockBatch(ctx, batch, domain.Sending); err != nil {
			return ch, nil, nil, err
		}
		after = domain.CloseTurn(ch, before, domain.Outcome{Kind: domain.Accepted}, time.Now()).Rows
		return ch, before, after, tx.SaveDeliveries(ctx, after)
	}
	count := func(ctx context.Context, tx delivery.Tx, ch *domain.CampaignChannel, before, after []domain.Delivery) error {
		counts, err := tx.Counters(ctx, *ch)
		if err != nil {
			return err
		}
		ch.ReadCounters(counts[delivery.ChannelRef{Campaign: id, Channel: domain.Email}])
		return ch.Settle(before, after)
	}
	for name, tt := range map[string]struct {
		steps func(context.Context, delivery.Tx) error
		want  string
	}{
		"a lock out of order": {func(ctx context.Context, tx delivery.Tx) error {
			if _, err := tx.LockCampaigns(ctx, id); err != nil {
				return err
			}
			_, err := tx.LockChannel(ctx, id, domain.Email)
			return err
		}, "lock order"},
		"a lock out of order whose error is ignored": {func(ctx context.Context, tx delivery.Tx) error {
			if _, err := tx.LockCampaigns(ctx, id); err != nil {
				return err
			}
			_, _ = tx.LockChannel(ctx, id, domain.Email)
			return nil
		}, "lock order"},
		"a preparation that locks its campaign late": {func(ctx context.Context, tx delivery.Tx) error {
			if _, err := tx.LockChannel(ctx, id, domain.Email); err != nil {
				return err
			}
			_, _, err := tx.LockQueuedCampaign(ctx, id)
			return err
		}, "locks its campaign first"},
		"people without their channel": {func(ctx context.Context, tx delivery.Tx) error {
			_, _, _, err := accept(ctx, tx)
			return err
		}, "without their channel"},
		"people ended by SQL without their channel": {func(ctx context.Context, tx delivery.Tx) error {
			ch, err := tx.LockChannel(ctx, waiting, domain.Email)
			if err != nil {
				return err
			}
			_, err = tx.EndWaiting(ctx, ch, domain.AllSkipped(domain.ChannelStopped), 10)
			return err
		}, "without their channel"},
		"a channel without the change of its counters": {func(ctx context.Context, tx delivery.Tx) error {
			ch, _, _, err := accept(ctx, tx)
			if err != nil {
				return err
			}
			return tx.SaveChannels(ctx, ch)
		}, "counted 0 people, 1 were saved"},
		"an open channel without a look at its counters": {func(ctx context.Context, tx delivery.Tx) error {
			ch, before, after, err := accept(ctx, tx)
			if err != nil {
				return err
			}
			if err := ch.Settle(before, after); err != nil {
				return err
			}
			return tx.SaveChannels(ctx, ch)
		}, "were not read"},
		"a finished channel left open": {func(ctx context.Context, tx delivery.Tx) error {
			ch, before, after, err := accept(ctx, tx)
			if err != nil {
				return err
			}
			if err := count(ctx, tx, &ch, before, after); err != nil {
				return err
			}
			return tx.SaveChannels(ctx, ch)
		}, "done but still open"},
		"a closed channel without its campaign": {func(ctx context.Context, tx delivery.Tx) error {
			ch, before, after, err := accept(ctx, tx)
			if err != nil {
				return err
			}
			if err := count(ctx, tx, &ch, before, after); err != nil {
				return err
			}
			ch.CloseIfDone(time.Now())
			return tx.SaveChannels(ctx, ch)
		}, "without a look at its campaign"},
	} {
		err := s.store().Transact(t.Context(), func(tx delivery.Tx) error { return tt.steps(t.Context(), tx) })
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", name, err)
		}
		if got := testkit.Query[string](t, s.db, "SELECT string_agg(status, ', ' ORDER BY status) FROM deliveries"); got != "pending, sending" {
			t.Errorf("%s: the deliveries became %s", name, got)
		}
	}
	// Only the invented state of this test is left. End it, so the common checks at the end hold.
	testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'delivered'")
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'delivered'")
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET status = 'completed', finished_at = now()")
	testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'completed', finished_at = now()")
}

// root is the variable at the start of a.b.c.
func root(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// outsiders finds steps of a transaction that can reach something outside it: the use case's own store
// would write in another transaction, and the provider would be called under locks (D38).
func outsiders(file *ast.File) (found []string, transactions int) {
	hasTx := func(f *ast.FuncType) bool {
		for _, p := range f.Params.List {
			if name, ok := p.Type.(*ast.Ident); ok && name.Name == "Tx" {
				return true
			}
		}
		return false
	}
	for _, decl := range file.Decls {
		f, ok := decl.(*ast.FuncDecl)
		if !ok || f.Body == nil {
			continue
		}
		if f.Recv != nil && hasTx(f.Type) {
			found = append(found, f.Name.Name+" is a method")
		}
		ast.Inspect(f.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			steps, ok := call.Args[len(call.Args)-1].(*ast.FuncLit)
			if !ok || !hasTx(steps.Type) {
				return true
			}
			transactions++
			owner := root(call.Fun)
			ast.Inspect(steps.Body, func(n ast.Node) bool {
				if name, ok := n.(*ast.Ident); ok && name.Name == owner {
					found = append(found, f.Name.Name+" uses "+owner)
				}
				return true
			})
			return false
		})
	}
	return found, transactions
}

func TestArchitecture_TransactionsReachNothingOutside(t *testing.T) {
	t.Parallel()
	parse := func(name string, source any) *ast.File {
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	for source, want := range map[string]int{
		"func (s *Sender) a() { s.store.Transact(ctx, func(tx Tx) error { return save(ctx, tx) }) }":          0,
		"func (s *Sender) a() { s.store.Transact(ctx, func(tx Tx) error { return s.store.Save(ctx) }) }":      1,
		"func (s *Sender) a() { s.store.Transact(ctx, func(tx Tx) error { return save(ctx, tx, s.store) }) }": 1,
		"func (s *Sender) save(ctx context.Context, tx Tx) error { return nil }":                              1,
		"func save(ctx context.Context, tx Tx) error { return nil }":                                          0,
		"func a(store Transactor) { store.Transact(ctx, func(tx Tx) error { return save(ctx, tx) }) }":        0,
		"func a(store Transactor) { store.Transact(ctx, func(tx Tx) error { return store.Save(ctx) }) }":      1,
	} {
		if found, _ := outsiders(parse("example.go", "package p\n"+source)); len(found) != want {
			t.Errorf("%s: %v", source, found)
		}
	}

	const dir = "../application/delivery"
	names, err := fs.Glob(os.DirFS(dir), "*.go")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, name := range names {
		found, n := outsiders(parse(dir+"/"+name, nil))
		total += n
		for _, why := range found {
			t.Errorf("%s: %s inside a transaction", name, why)
		}
	}
	if total == 0 {
		t.Fatal("no transaction was checked")
	}
}
