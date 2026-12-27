package domain

import (
	"slices"
	"testing"
	"time"
)

func TestCampaignChannel_CountersFollowThePeople(t *testing.T) {
	t.Parallel()
	id, now := NewID[campaignTag](), time.Now()
	person := func(status DeliveryStatus, reason string) Delivery {
		return Delivery{ID: NewID[deliveryTag](), CampaignID: id, Channel: SMS, Status: status, Reason: reason}
	}
	ch, err := RestoreCampaignChannel(CampaignChannelState{CampaignID: id, Channel: SMS, Status: ChannelSending, Target: 3})
	if err != nil {
		t.Fatal(err)
	}
	if ch.IsCounted() || ch.CloseIfDone(now) {
		t.Error("closed without looking at the counters")
	}
	ch.ReadCounters([]StatusCount{{Status: Sending, Count: 2}, {Status: Delivered, Count: 1}})
	before := []Delivery{person(Sending, ""), person(Sending, "")}
	after := []Delivery{before[0].become(Delivered, ""), before[1]}
	if err := ch.Settle(before, after); err != nil {
		t.Fatal(err)
	}
	if want := []StatusCount{{Status: Delivered, Count: 1}, {Status: Sending, Count: -1}}; !slices.Equal(ch.Moves(), want) {
		t.Errorf("moves %+v", ch.Moves())
	}
	if ch.CloseIfDone(now) || ch.IsChanged() {
		t.Error("closed while somebody is on the way")
	}
	if err := ch.Settle(after[1:], []Delivery{after[1].Failed(Landline)}); err != nil {
		t.Fatal(err)
	}
	if !ch.CloseIfDone(now) || !ch.IsChanged() || ch.State().Status != ChannelCompleted || ch.Settled() != 3 {
		t.Errorf("not closed: %+v", ch.State())
	}

	cancelled, err := RestoreCampaignChannel(CampaignChannelState{
		CampaignID: id, Channel: SMS, Status: ChannelCancelling, Target: 7, CancelReason: new(CancelledByUser),
	})
	if err != nil {
		t.Fatal(err)
	}
	waiting := []StatusCount{{Status: Pending, Count: 5}, {Status: Pending, Reason: ReasonRetry, Count: 2}}
	cancelled.ReadCounters(waiting)
	cancelled.SettleAll(waiting, AllSkipped(ChannelStopped))
	if want := []StatusCount{
		{Status: Pending, Count: -5}, {Status: Pending, Reason: ReasonRetry, Count: -2},
		{Status: Skipped, Reason: string(ChannelStopped), Count: 7},
	}; !slices.Equal(cancelled.Moves(), want) || cancelled.Settled() != 7 || !cancelled.CloseIfDone(now) {
		t.Errorf("everybody ended: moves %+v, %+v", cancelled.Moves(), cancelled.State())
	}

	foreign := person(Sending, "")
	foreign.Channel = Email
	stranger := person(Sending, "")
	stranger.CampaignID = NewID[campaignTag]()
	for name, d := range map[string]Delivery{"another channel": foreign, "another campaign": stranger} {
		if ch.Settle([]Delivery{d}, []Delivery{d}) == nil {
			t.Errorf("a delivery of %s was counted", name)
		}
	}
	if ch.Settle(before, before[:1]) == nil {
		t.Error("a lost person was not noticed")
	}
}
