package ui

import (
	"slices"
	"sync/atomic"
	"time"
)

// maxMessages is how many Messages the history keeps, dropping the oldest
// beyond it, so a session left open for days doesn't grow without bound.
const maxMessages = 500

// historyRevs numbers each change to any messageHistory, so no two
// histories, even copies that went separate ways, share a rev.
var historyRevs atomic.Int64

// messageBatch is the Messages delivered by one update, and when. Batches
// alike delivered one after another are kept as one, at the latest time.
type messageBatch struct {
	at       time.Time
	messages []message
	// first is the number of Messages delivered before the batch, so its
	// Messages are numbered from first+1.
	first   int
	repeats int // how many times the batch was delivered in a row
	id      int // the batch's number, from 1, in the session
	dropped int // how many of its first Messages were dropped
}

// messageHistory is the session's newest Messages, up to maxMessages, in
// batches in the order they were delivered, kept on the root model for the
// whole session, in memory only. It knows which of them have been seen:
// the first ones, which the pane has shown, and any shown in an alert
// since.
type messageHistory struct {
	batches []messageBatch
	count   int // how many Messages have been delivered
	kept    int // how many Messages the batches hold
	ids     int // how many batches have been kept
	seen    int // how many of the first Messages have been seen
	// acknowledged is the numbers, from 1, of the Messages after the
	// first seen that have been seen in an alert.
	acknowledged map[int]bool
	// rev changes whenever the batches do, so their rendering can be
	// cached until then.
	rev int64
}

// add keeps messages delivered at at as one batch, or, when they are the
// same as the batch before, counts that batch once more at at. A batch with
// no Messages keeps nothing. Beyond maxMessages, the oldest are dropped.
func (h *messageHistory) add(at time.Time, messages []message) {
	if len(messages) == 0 {
		return
	}
	if n := len(h.batches); n > 0 && slices.Equal(h.batches[n-1].messages, messages) {
		last := &h.batches[n-1]
		last.at, last.first = at, h.count
		last.repeats++
	} else {
		h.ids++
		h.batches = append(h.batches, messageBatch{at: at, messages: messages, first: h.count, repeats: 1, id: h.ids})
		h.kept += len(messages)
	}
	h.count += len(messages)
	h.drop(h.kept - maxMessages)
	h.rev = historyRevs.Add(1)
}

// drop forgets the oldest n Messages, counting them as seen, as they can't
// be shown any more.
func (h *messageHistory) drop(n int) {
	for n > 0 {
		b := &h.batches[0]
		if len(b.messages) > n {
			b.messages = b.messages[n:]
			b.first += n
			b.dropped += n
			h.kept -= n
			break
		}
		n -= len(b.messages)
		h.kept -= len(b.messages)
		h.batches = h.batches[1:]
	}
	if len(h.batches) > 0 {
		h.markSeen(h.batches[0].first)
	}
}

// newestID is the id of the newest batch, or 0 while there is none.
func (h messageHistory) newestID() int {
	if len(h.batches) == 0 {
		return 0
	}
	return h.batches[len(h.batches)-1].id
}

// markSeen counts the first n Messages as seen.
func (h *messageHistory) markSeen(n int) {
	h.seen = max(h.seen, min(n, h.count))
	for k := range h.acknowledged {
		if k <= h.seen {
			delete(h.acknowledged, k)
		}
	}
}

// acknowledge counts the Message numbered n, from 1, as seen, as it was
// shown in an alert that has been dismissed.
func (h *messageHistory) acknowledge(n int) {
	if n <= h.seen {
		return
	}
	if h.acknowledged == nil {
		h.acknowledged = map[int]bool{}
	}
	h.acknowledged[n] = true
}

// unseen is how many Messages have not been seen yet.
func (h messageHistory) unseen() int {
	return h.count - h.seen - len(h.acknowledged)
}

// worstUnseen is the most serious kind of the Messages not seen yet, an
// error over a warning over news, and false while all have been seen.
func (h messageHistory) worstUnseen() (messageKind, bool) {
	worst, any := messageInfo, false
	for _, b := range h.batches {
		// Each delivery of a batch alike the one before is numbered
		// right before it.
		for r := range b.repeats {
			for i, msg := range b.messages {
				n := b.first - r*len(b.messages) + i + 1
				if n > h.seen && !h.acknowledged[n] {
					worst, any = max(worst, msg.kind), true
				}
			}
		}
	}
	return worst, any
}
