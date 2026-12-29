package scenario

import (
	"maps"
	"slices"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

func at(after time.Duration) time.Time { return time.Unix(1_800_000_000, 0).Add(after) }

// ofAI is what a run leaves whose campaign was written: the calls, and when a person saw the error and
// asked again.
func ofAI(kind string, failed, retried time.Duration, calls ...aiCall) func() (*evidence, Fault) {
	return func() (*evidence, Fault) {
		f := Fault{ID: "f", Kind: kind}
		e := &evidence{status: domain.CampaignReady, isWritten: true, faults: []Fault{f}, zero: at(0), calls: slices.Clone(calls)}
		if failed > 0 {
			e.failedAt, e.retriedAt = at(failed), []time.Time{at(retried)}
		}
		if kind == aiWorkerDeath {
			e.deaths = []death{{Fault: "f", Service: "worker", Container: "c", At: at(3 * time.Second), ReopenAt: at(63 * time.Second)}}
		}
		return e, f
	}
}

func call(after time.Duration, kind, outcome string) aiCall {
	return aiCall{At: at(after), Kind: kind, Outcome: outcome}
}

func init() {
	const s = time.Second
	rule := call(1*s, callRule, callAnswered)
	failed := ofAI(aiError, 4*s, 5*s, rule, call(2*s, callText, callRefused), call(3*s, callText, callRefused), call(6*s, callText, callAnswered))
	silent := ofAI(aiSilence, 107*s, 108*s, rule, call(2*s, callText, callSilent), call(109*s, callText, callAnswered))
	maps.Copy(faultCases, map[string]faultCase{
		promiseErrorShown: {failed, "", map[string]func(*evidence){
			"too late":         func(e *evidence) { e.failedAt = at(113 * s) },
			"never":            func(e *evidence) { e.failedAt = time.Time{} },
			"not repeated":     func(e *evidence) { e.calls = slices.Delete(e.calls, 1, 2) },
			"repeated for you": func(e *evidence) { e.calls = append(e.calls, e.calls[1]) },
		}},
		promiseNotByItself: {silent, "", map[string]func(*evidence){
			"repeated": func(e *evidence) { e.retriedAt = []time.Time{at(110 * s)} },
		}},
		promiseRetryWorks: {silent, "", map[string]func(*evidence){
			"no texts": func(e *evidence) { e.isWritten = false },
		}},
		promiseCorrectedOnce: {
			ofAI(aiBroken, 0, 0, call(1*s, callRule, callBroken), call(2*s, callRule, callAnswered), call(3*s, callText, callAnswered)),
			"", map[string]func(*evidence){
				"never":  func(e *evidence) { e.calls = slices.Delete(e.calls, 1, 2) },
				"again":  func(e *evidence) { e.calls = append(e.calls, call(4*s, callRule, callAnswered)) },
				"failed": func(e *evidence) { e.failedAt = at(2 * s) },
			},
		},
		promiseWritingAgain: {
			ofAI(aiWorkerDeath, 0, 0, rule, call(2*s, callText, callAnswered), call(150*s, callText, callAnswered)),
			"", map[string]func(*evidence){
				"too late": func(e *evidence) { e.calls[2].At = at(63*s + 181*s) },
				"never":    func(e *evidence) { e.calls = e.calls[:2] },
			},
		},
	})
}

func TestJudge_PaidCalls(t *testing.T) {
	t.Parallel()
	const s = time.Second
	rule, text := call(1*s, callRule, callAnswered), call(2*s, callText, callAnswered)
	for name, tt := range map[string]struct {
		kind  string
		calls []aiCall
		do    func(*evidence)
		want  string
		paid  int
	}{
		"refused calls are free": {aiError, []aiCall{rule, call(2*s, callText, callRefused), call(3*s, callText, callRefused), call(4*s, callText, callAnswered)}, nil, kept, 2},
		"a second right answer":  {aiError, []aiCall{rule, text, call(3*s, callText, callAnswered)}, nil, broken, 3},
		"after a crash":          {aiWorkerDeath, []aiCall{rule, text, call(150*s, callText, callAnswered)}, nil, kept, 3},
		"twice after a crash":    {aiWorkerDeath, []aiCall{rule, text, call(150*s, callText, callAnswered), call(151*s, callText, callAnswered)}, nil, broken, 4},
		"a hole in the record":   {aiError, []aiCall{rule}, nil, untested, 1},
		"nothing recorded":       {aiError, nil, nil, untested, 0},
		"never written":          {aiError, []aiCall{rule}, func(e *evidence) { e.isWritten = false }, kept, 1},
	} {
		e, _ := ofAI(tt.kind, 0, 0, tt.calls...)()
		if tt.do != nil {
			tt.do(e)
		}
		list := judge(e)
		v := list[slices.IndexFunc(list, func(v verdict) bool { return v.Promise == promiseNoNeedless })]
		if v.Result != tt.want || v.Checked != tt.paid {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestPromised_ARunOfTheAISendsNothing(t *testing.T) {
	t.Parallel()
	list := promised([]Fault{{ID: "a", Kind: aiBroken}, {ID: "b", Kind: valkeyDeath, Seconds: 30}})
	var names []string
	for _, v := range list {
		names = append(names, v.Promise)
	}
	if want := []string{promiseReady, promiseNoNeedless, promiseCorrectedOnce}; !slices.Equal(names, want) {
		t.Errorf("%v, want %v", names, want)
	}
}
