package ui

import "time"

// messageBatch is the Messages delivered by one update, and when.
type messageBatch struct {
	at       time.Time
	messages []message
	// first is the number of Messages delivered before the batch, so its
	// Messages are numbered from first+1.
	first int
}

// messageHistory is every Message of the session, in batches in the order
// they were delivered, kept on the root model for the whole session, in
// memory only. It knows how many of them have been seen.
type messageHistory struct {
	batches []messageBatch
	count   int // how many Messages have been delivered
	seen    int // how many of the first Messages have been seen
}

// add keeps messages delivered at at as one batch. A batch with no
// Messages keeps nothing.
func (h *messageHistory) add(at time.Time, messages []message) {
	if len(messages) == 0 {
		return
	}
	h.batches = append(h.batches, messageBatch{at: at, messages: messages, first: h.count})
	h.count += len(messages)
}

// markSeen counts the first n Messages as seen.
func (h *messageHistory) markSeen(n int) {
	h.seen = max(h.seen, min(n, h.count))
}

// unseen is how many Messages have not been seen yet, all after the ones
// that have.
func (h messageHistory) unseen() int {
	return h.count - h.seen
}
