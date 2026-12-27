package delivery

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// WakeChannels is the safety net for a chain that broke.
func (s *Sender) WakeChannels(ctx context.Context) error {
	for _, channel := range domain.Channels {
		isWoken, err := s.store.WakeChannel(ctx, channel)
		if err != nil {
			return err
		}
		if isWoken {
			s.log.Info("send chain started by the timer", obs.Ctx(ctx), zap.String("channel", string(channel)))
			obs.Count(ctx, obs.RestartedChains, 1, "channel", string(channel))
		}
	}
	return nil
}
