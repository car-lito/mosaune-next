package tmdb

import "context"

// A key session: the key, its revision, and a context cancelled as soon as
// the key is replaced or removed. Every call to TMDB made with a key runs in
// its session, so that a change of key stops the calls still in progress;
// every result is written only if the key is still the one of its session,
// checked under the lock that covers the write (keyHeld).

type session struct {
	key *Key
	rev int
	ctx context.Context // cancelled when the key changes
}

// session returns the current key session. key is nil without a key.
func (r *running) session() session {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return session{key: r.saved.Key, rev: r.saved.Revision, ctx: r.keyCtx}
}

// bind derives, from the context of a request or of the background work, a
// context also cancelled when the key of the session changes.
func (s session) bind(ctx context.Context) (context.Context, context.CancelFunc) {
	c, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	return c, func() {
		stop()
		cancel()
	}
}

// keyHeld runs write while the key is still at revision rev, holding the
// key lock for reading: a change of key waits for the write, and a write
// after the change does nothing (false). rev < 0 means: not obtained with a
// key (saved data), always written.
func (r *running) keyHeld(rev int, write func()) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if rev >= 0 && r.saved.Revision != rev {
		return false
	}
	write()
	return true
}

// afterAnswer is set only by the tests: it runs between a successful answer
// of TMDB and the check of its key, to change the key at that moment.
var afterAnswer func()

func answered() {
	if afterAnswer != nil {
		afterAnswer()
	}
}

// newKeySession replaces the key context; the caller holds mu for writing.
func (r *running) newKeySession() {
	if r.keyStop != nil {
		r.keyStop()
	}
	r.keyCtx, r.keyStop = context.WithCancel(context.Background())
}
