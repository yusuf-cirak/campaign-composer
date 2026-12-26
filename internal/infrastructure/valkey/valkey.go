// Package valkey keeps the live text of a running generation and the provider's acceptance records.
// Postgres holds the truth: every error here is counted and survived.
package valkey

import (
	"fmt"

	"github.com/valkey-io/valkey-go"
	"github.com/valkey-io/valkey-go/valkeyotel"
	"go.uber.org/zap"
)

// Open returns a client that connects on its own once Valkey is up.
func Open(addr string, log *zap.Logger) (valkey.Client, error) {
	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{addr}, ForceSingleClient: true, DisableRetry: true,
	})
	if client == nil {
		return nil, fmt.Errorf("creating valkey client: %w", err)
	}
	if err != nil {
		log.Warn("valkey is not reachable yet", zap.Error(err))
	}
	// valkeyotel.NewClient drops the client when the first connection fails, and we start without Valkey.
	return valkeyotel.WithClient(client), nil //nolint:staticcheck // see above
}
