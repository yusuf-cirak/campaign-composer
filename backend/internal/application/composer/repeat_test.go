package composer

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
)

type stubLLM struct {
	calls int
	write func(ctx context.Context, n int) error
}

func (*stubLLM) MostUSD(Call) float64 { return 0 }

func (s *stubLLM) Write(ctx context.Context, _ Call, _ func(string)) (Answer, error) {
	s.calls++
	return Answer{}, s.write(ctx, s.calls)
}

func TestWrite_RepeatsOnlyARefusalToStart(t *testing.T) {
	busy := func(after time.Duration) error {
		return &LLMError{Code: domain.AIUnavailable, IsTemporary: true, RetryAfter: after}
	}
	for name, tt := range map[string]struct {
		write func(ctx context.Context, n int) error
		calls int
		took  time.Duration
		fails bool
	}{
		"success":       {func(context.Context, int) error { return nil }, 1, 0, false},
		"busy once":     {func(_ context.Context, n int) error { return map[int]error{1: busy(0)}[n] }, 2, time.Second, false},
		"busy twice":    {func(context.Context, int) error { return busy(7 * time.Second) }, 2, 7 * time.Second, true},
		"wait too long": {func(context.Context, int) error { return busy(5 * time.Minute) }, 1, 0, true},
		"broken answer": {func(context.Context, int) error { return &LLMError{Code: domain.AIUnavailable} }, 1, 0, true},
		"timeout": {func(ctx context.Context, _ int) error {
			<-ctx.Done()
			return ctx.Err()
		}, 1, callTime, true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				begin, ai := time.Now(), &stubLLM{write: tt.write}
				job := &generation{Generator: &Generator{llm: ai, log: zap.NewNop()}, deadline: begin.Add(callTime)}
				_, err := job.write(t.Context(), Call{}, func(string) {})
				var refused *LLMError
				took, most := time.Since(begin), tt.took
				if tt.calls > 1 {
					most += tt.took / 4 // the most jitter
				}
				if ai.calls != tt.calls || took < tt.took || took > most || errors.As(err, &refused) != tt.fails {
					t.Errorf("%d calls in %v, %v", ai.calls, took, err)
				}
			})
		})
	}
}
