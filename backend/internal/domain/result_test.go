package domain

import (
	"testing"
	"time"
)

var testWaits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

func channelIn(t *testing.T, channel Channel, status ChannelStatus) CampaignChannel {
	t.Helper()
	s := CampaignChannelState{Channel: channel, Status: status, Target: 1}
	if status == ChannelCancelling || status == ChannelCancelled {
		s.CancelReason = new(CancelledByUser)
	}
	if status == ChannelCompleted || status == ChannelCancelled {
		s.FinishedAt = new(time.Now())
	}
	ch, err := RestoreCampaignChannel(s)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

func TestApplyResults_EveryResultMeetsTheStateItFinds(t *testing.T) {
	t.Parallel()
	now := time.Now()
	batch, older := NewBatchID(), NewBatchID()
	const stop FailReason = "stop" // only of this test
	for name, tt := range map[string]struct {
		channel  Channel
		closed   ChannelStatus // sending unless set
		status   DeliveryStatus
		attempts int
		batch    BatchID // of the result
		result   ResultStatus
		reason   FailReason
		want     string
		optsOut  bool
		isFault  bool
	}{
		"delivered":                          {SMS, "", ProviderSent, 1, batch, ResultDelivered, "", "delivered ", false, false},
		"delivered before our own note":      {SMS, "", Sending, 0, batch, ResultDelivered, "", "delivered ", false, false},
		"delivered while the answer is lost": {SMS, "", Unknown, 0, batch, ResultDelivered, "", "delivered ", false, false},
		"delivered by an older attempt":      {SMS, "", Sending, 1, older, ResultDelivered, "", "delivered ", false, false},
		"delivered while a retry waits":      {SMS, "", Pending, 1, older, ResultDelivered, "", "delivered ", false, false},
		"delivered after we gave up":         {Email, ChannelCompleted, Unconfirmed, 1, batch, ResultDelivered, "", "delivered ", false, false},
		"delivered after a failure":          {SMS, "", Failed, 1, batch, ResultDelivered, "", "failed x", false, false},
		"failure of an older attempt":        {SMS, "", ProviderSent, 2, older, ResultUndelivered, Landline, "provider_sent ", false, false},
		"failure after the delivery":         {SMS, "", Delivered, 1, batch, ResultUndelivered, Landline, "delivered ", false, false},
		"failure told twice":                 {SMS, "", Pending, 1, batch, ResultUndelivered, Unreachable, "pending retry", false, false},
		"phone off, first time":              {SMS, "", ProviderSent, 1, batch, ResultUndelivered, Unreachable, "pending retry", false, false},
		"phone off before our own note":      {SMS, "", Sending, 0, batch, ResultUndelivered, Unreachable, "pending retry", false, false},
		"phone off, last retry":              {SMS, "", ProviderSent, 4, batch, ResultUndelivered, Unreachable, "failed unreachable", false, false},
		"phone off, channel cancelled":       {SMS, ChannelCancelling, ProviderSent, 1, batch, ResultUndelivered, Unreachable, "failed unreachable", false, false},
		"phone off after we gave up":         {SMS, "", Unconfirmed, 1, batch, ResultUndelivered, Unreachable, "failed unreachable", false, false},
		"landline":                           {SMS, "", ProviderSent, 1, batch, ResultUndelivered, Landline, "failed landline", false, true},
		"unknown number":                     {SMS, "", ProviderSent, 1, batch, ResultUndelivered, UnknownNumber, "failed unknown_number", false, true},
		"wrong number":                       {SMS, "", ProviderSent, 1, batch, ResultFailed, InvalidFormat, "failed invalid_format", false, true},
		"text refused":                       {SMS, "", ProviderSent, 1, batch, ResultUndelivered, ContentRejected, "failed content_rejected", false, false},
		"no mailbox":                         {Email, "", ProviderSent, 1, batch, ResultUndelivered, MailboxNotFound, "failed mailbox_not_found", false, true},
		"mailbox full":                       {Email, "", ProviderSent, 1, batch, ResultUndelivered, MailboxFull, "failed mailbox_full", false, false},
		"email refused":                      {Email, "", ProviderSent, 1, batch, ResultUndelivered, ContentRejected, "failed content_rejected", false, false},
		"unknown code":                       {Email, "", ProviderSent, 1, batch, ResultUndelivered, UnrecognizedError, "failed unrecognized_error", false, false},
		"no code at all":                     {SMS, "", ProviderSent, 1, batch, ResultFailed, UnrecognizedError, "failed unrecognized_error", false, false},
		"email late":                         {Email, "", ProviderSent, 1, batch, ResultDeferred, UnrecognizedError, "provider_sent ", false, false},
		"stop":                               {SMS, "", ProviderSent, 1, batch, ResultFailed, stop, "skipped consent_revoked", true, false},
		"stop to an older attempt":           {SMS, "", ProviderSent, 2, older, ResultFailed, stop, "provider_sent ", true, false},
		"spam complaint":                     {Email, "", Delivered, 1, batch, ResultSpamReport, "", "delivered ", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if tt.closed == "" {
				tt.closed = ChannelSending
			}
			d := Delivery{ID: DeliveryID(NewBatchID()), CustomerID: 7, Status: tt.status, Attempts: tt.attempts, BatchID: &batch}
			switch tt.status {
			case Failed:
				d.Reason = "x"
			case Pending:
				d.Reason, d.NextAttemptAt = ReasonRetry, new(now.Add(time.Minute))
			case ProviderSent:
				d.ProviderSentAt, d.NextCheckAt = &now, new(now.Add(time.Minute))
			case Sending, Unknown, Delivered, Skipped, Unconfirmed:
			}
			e := ApplyResults(channelIn(t, tt.channel, tt.closed), []Delivery{d},
				[]Report{{Result: Result{Delivery: d.ID, Batch: tt.batch, Status: tt.result}, Reason: tt.reason, IsStop: tt.reason == stop}}, testWaits, now)
			got := e.Rows[0]
			if text := string(got.Status) + " " + got.Reason; text != tt.want {
				t.Errorf("became %q, want %q", text, tt.want)
			}
			if (len(e.OptOuts) == 1) != tt.optsOut || (len(e.Faults) == 1) != tt.isFault {
				t.Errorf("opt-outs %v, faults %v", e.OptOuts, e.Faults)
			}
			if (got.Status == Pending) != (got.NextAttemptAt != nil) || (got.Status == ProviderSent) != (got.NextCheckAt != nil) {
				t.Errorf("times do not fit the status: %+v", got)
			}
		})
	}
}

func TestApplyResults_RetriesWaitLongerEachTime(t *testing.T) {
	t.Parallel()
	now, batch := time.Now(), NewBatchID()
	for i, wait := range testWaits {
		d := Delivery{Status: ProviderSent, Attempts: i + 1, BatchID: &batch, ProviderSentAt: &now, NextCheckAt: &now}
		e := ApplyResults(channelIn(t, SMS, ChannelSending), []Delivery{d},
			[]Report{{Result: Result{Batch: batch, Status: ResultUndelivered}, Reason: Unreachable}}, testWaits, now)
		if got := e.Rows[0].NextAttemptAt; got == nil || got.Sub(now) != wait || !e.NeedsRetry {
			t.Errorf("attempt %d waits until %v, want %v", i+1, got, wait)
		}
	}
}

func TestAsked_TimesDoubleAndEnd(t *testing.T) {
	t.Parallel()
	for channel, want := range map[Channel][]time.Duration{
		SMS:   {15 * time.Minute, 35 * time.Minute, time.Hour},
		Email: {45 * time.Minute, 105 * time.Minute, 165 * time.Minute},
	} {
		sent := time.Now()
		d := Delivery{Status: Sending}.accepted(channel, sent)
		for i, w := range want {
			if d = d.checked(channel, true, *d.NextCheckAt); d.NextCheckAt == nil || d.NextCheckAt.Sub(sent) != w {
				t.Fatalf("%s question %d is at %v, want %v", channel, i+2, d.NextCheckAt, w)
			}
		}
		late := d.checked(channel, false, sent.Add(73*time.Hour))
		if late.Status != Unconfirmed || late.Reason != ReasonNoResult {
			t.Errorf("%s ended as %s", channel, late.Status)
		}
		if again := d.checked(channel, false, sent.Add(time.Minute)); again.NextCheckAt.Sub(sent) >= 2*time.Minute {
			t.Errorf("an unanswered question is asked again only after %v", again.NextCheckAt.Sub(sent))
		}
	}
}

func TestJudgeBatch_OnlyBeforeTheFirstDelivery(t *testing.T) {
	t.Parallel()
	waiting, delivered := StatusCount{Pending, "", 5}, StatusCount{Delivered, "", 1}
	all := func(reason FailReason) []StatusCount { return []StatusCount{{Failed, string(reason), 3}} }
	for name, tt := range map[string]struct {
		channel             []StatusCount
		batch               []StatusCount
		isCancel, isPausing bool
	}{
		"text refused":                  {[]StatusCount{waiting}, all(ContentRejected), true, false},
		"text refused, one got it":      {[]StatusCount{waiting, delivered}, all(ContentRejected), false, false},
		"text refused, one on the way":  {[]StatusCount{waiting}, append(all(ContentRejected), StatusCount{ProviderSent, "", 1}), false, false},
		"two reasons":                   {[]StatusCount{waiting}, append(all(ContentRejected), all(UnrecognizedError)...), false, false},
		"everybody skipped":             {[]StatusCount{waiting}, []StatusCount{{Skipped, string(ConsentRevoked), 3}}, false, false},
		"nobody":                        {[]StatusCount{waiting}, nil, false, false},
		"unknown code":                  {[]StatusCount{waiting}, all(UnrecognizedError), false, true},
		"unknown code, one got it":      {[]StatusCount{waiting, delivered}, all(UnrecognizedError), false, false},
		"unknown code, last batch":      {[]StatusCount{}, all(UnrecognizedError), false, false},
		"wrong addresses":               {[]StatusCount{waiting}, all(Landline), false, false},
		"text refused, never looked up": {nil, all(ContentRejected), false, false},
	} {
		ch := channelIn(t, SMS, ChannelSending)
		if tt.channel != nil {
			ch.ReadCounters(tt.channel)
		}
		cancel, pause := ch.JudgeBatch(tt.batch)
		if (cancel != nil) != tt.isCancel || (pause != nil) != tt.isPausing {
			t.Errorf("%s: cancel %v, pause %v", name, cancel, pause)
		}
	}
}
