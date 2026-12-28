package mockprovider

import (
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	delivered   = "delivered"
	undelivered = "undelivered"
	deferred    = "deferred"
	failed      = "failed"
	spamReport  = "spamreport"
	sent        = "sent"

	maxPerSecond = 100
)

// channel is the state of SMS or email. The two never affect each other.
type channel struct {
	name string

	mu       sync.Mutex
	rnd      *rand.Rand
	window   []sending
	batches  map[string][]*message
	order    []*message
	scenario *scenario
	refusals int
}

type sending struct {
	at    time.Time
	count int
}

// message is one accepted person. shortcut: kept in memory until restart, fine for a demo provider.
type message struct {
	received
	errorCode string
}

// outcome is what will be reported about a person, in order.
type outcome struct{ status, code string }

func newChannel(name string, seed uint64) *channel {
	return &channel{
		name: name, batches: map[string][]*message{},
		rnd: rand.New(rand.NewPCG(seed, uint64(len(name)))), //nolint:gosec // repeatable on purpose
	}
}

func (c *channel) set(s *scenario) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scenario = s
}

// take removes and returns the next scripted answer. It reports whether the channel has a scenario.
func (c *channel) take(from func(*scenario) *[]scenarioResponse) (next scenarioResponse, hasNext, hasScenario bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scenario == nil {
		return scenarioResponse{}, false, false
	}
	queue := from(c.scenario)
	if len(*queue) == 0 {
		return scenarioResponse{}, false, true
	}
	next = (*queue)[0]
	*queue = (*queue)[1:]
	return next, true, true
}

func (c *channel) roll() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rnd.Float64()
}

// allow applies the limit of 100 recipients in any window of one second.
func (c *channel) allow(count int, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.window = slices.DeleteFunc(c.window, func(s sending) bool { return now.Sub(s.at) >= time.Second })
	total := count
	for _, s := range c.window {
		total += s.count
	}
	if total > maxPerSecond {
		return false
	}
	c.window = append(c.window, sending{at: now, count: count})
	return true
}

// retryAfter alternates between the two forms HTTP allows.
func (c *channel) retryAfter(now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refusals++
	if c.refusals%2 == 1 {
		return "1"
	}
	const httpDate = "Mon, 02 Jan 2006 15:04:05 GMT"
	return now.Add(2 * time.Second).UTC().Format(httpDate)
}

// accept records the batch and decides every person's fate, unless a plan did.
func (c *channel) accept(request sendRequest, planned [][]outcome, personErrors float64, now time.Time) ([]*message, [][]outcome) {
	c.mu.Lock()
	defer c.mu.Unlock()
	messages := make([]*message, len(request.To))
	fates := make([][]outcome, len(request.To))
	for i, to := range request.To {
		text := request.Content.Text
		if c.name == "email" {
			text = request.Content.HTML
		}
		m := &message{received: received{
			Channel: c.name, Address: to.Address, Tags: to.Tags, Status: sent, AcceptedAt: now,
			Subject: fill(request.Content.Subject, to.Variables), Text: fill(text, to.Variables),
		}}
		messages[i] = m
		if planned != nil {
			fates[i] = planned[i]
		} else {
			fates[i] = c.fate(to.Address, personErrors)
		}
		c.order = append(c.order, m)
		batch := to.Tags["batch_id"]
		c.batches[batch] = append(c.batches[batch], m)
	}
	return messages, fates
}

func fill(text string, variables map[string]string) string {
	for name, value := range variables {
		text = strings.ReplaceAll(text, "{{"+name+"}}", value)
	}
	return text
}

// faults lists what goes wrong and how much of the error rate it takes. Address faults come first:
// they depend on the address alone, so a landline is a landline in every campaign.
var faults = map[string][]struct {
	share     float64
	isAddress bool
	outcomes  []outcome
}{
	"sms": {
		{0.15, true, []outcome{{undelivered, "30006"}}}, // landline
		{0.05, true, []outcome{{undelivered, "30005"}}}, // unknown number
		{0.60, false, []outcome{{undelivered, "30003"}}},
		{0.10, false, []outcome{{undelivered, "30007"}}},
		{0.10, false, []outcome{{failed, "21610"}}},
	},
	"email": {
		{0.20, true, []outcome{{undelivered, "5.1.1"}}}, // no such mailbox
		{0.50, false, []outcome{{deferred, "4.2.1"}, {delivered, ""}}},
		{0.10, false, []outcome{{undelivered, "5.2.2"}}}, // mailbox full
		{0.10, false, []outcome{{undelivered, "5.7.1"}}},
		{0.10, false, []outcome{{delivered, ""}, {spamReport, ""}}},
	},
}

func (c *channel) fate(address string, errorRate float64) []outcome {
	if c.scenario != nil {
		return c.scriptedFate(address)
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(address))
	const buckets = 1 << 16
	fixed, random := float64(hash.Sum32()%buckets)/buckets, c.rnd.Float64()
	for _, f := range faults[c.name] {
		share := f.share * errorRate
		position := &random
		if f.isAddress {
			position = &fixed
		}
		if *position < share {
			return f.outcomes
		}
		*position -= share
	}
	return []outcome{{delivered, ""}}
}

func (c *channel) scriptedFate(address string) []outcome {
	for i := range c.scenario.Outcomes {
		o := &c.scenario.Outcomes[i]
		if (o.Address != "" && o.Address != address) || o.Times < 0 {
			continue
		}
		if o.Times > 0 {
			if o.Times--; o.Times == 0 {
				o.Times = -1 // used up
			}
		}
		switch {
		case o.Status == deferred:
			return []outcome{{deferred, o.ErrorCode}, {delivered, ""}}
		case o.Status == spamReport:
			return []outcome{{delivered, ""}, {spamReport, ""}}
		case o.Status != "":
			return []outcome{{o.Status, o.ErrorCode}}
		case o.ErrorCode == "":
			return []outcome{{delivered, ""}}
		default:
			return []outcome{{undelivered, o.ErrorCode}}
		}
	}
	return []outcome{{delivered, ""}}
}

// report changes what a query answers. A spam complaint does not undo the delivery.
func (c *channel) report(m *message, o outcome) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if o.status == deferred || o.status == spamReport {
		return
	}
	m.Status, m.errorCode = o.status, o.code
}

// page reads a part of a batch. It reports false for a batch never seen here.
func (c *channel) page(batch string, offset, size int) (queryResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scenario != nil && c.scenario.Queries.MaxPageSize > 0 {
		size = min(size, c.scenario.Queries.MaxPageSize)
	}
	all, isKnown := c.batches[batch]
	response := queryResponse{Messages: []messageStatus{}}
	for _, m := range all[min(offset, len(all)):min(offset+size, len(all))] {
		status := messageStatus{Tags: m.Tags, Status: m.Status}
		if m.errorCode != "" {
			code := m.errorCode
			status.ErrorCode = &code
		}
		response.Messages = append(response.Messages, status)
	}
	if offset+size < len(all) {
		response.Pagination.Next = new(strconv.Itoa(offset + size))
	}
	return response, isKnown
}

func (c *channel) all() []received {
	c.mu.Lock()
	defer c.mu.Unlock()
	list := make([]received, 0, len(c.order))
	for _, m := range c.order {
		list = append(list, m.received)
	}
	return list
}

// plan decides how the reports of one batch travel.
func (c *channel) plan(faultRate float64, delay time.Duration) webhookPlan {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scenario != nil {
		return c.scenario.Webhooks
	}
	p := webhookPlan{DelayMS: int(delay / time.Millisecond)}
	if c.rnd.Float64() >= faultRate {
		return p
	}
	switch c.rnd.IntN(4) {
	case 0:
		p.DelayMS *= lateFactor
	case 1:
		p.Duplicate = true
	case 2:
		p.Shuffle = true
	default:
		p.Drop = true
	}
	return p
}
