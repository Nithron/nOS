package alerts

import (
	"fmt"
	"time"
)

// Sending (pre-v1 F-11): notices wait in a queue and are sent outside the
// engine's lock, each up to len(retryDelays)+1 times. Quiet hours hold a
// notice until they end; a channel's rate limit counts its sends in the
// last hour. A channel keeps its last result.

type delivery struct {
	channelID string
	msg       NotificationMessage
	try       int
}

// defaultRetryDelays are the waits before the second, third and fourth
// tries.
var defaultRetryDelays = []time.Duration{time.Second, 10 * time.Second, time.Minute}

func errorf(format string, a ...interface{}) error { return fmt.Errorf(format, a...) }

func (e *Engine) enqueue(channelID string, msg NotificationMessage) {
	select {
	case e.queue <- delivery{channelID: channelID, msg: msg}:
	default:
		e.logger.Error().Str("channel", channelID).Msg("The alert queue is full; a notice was dropped")
	}
}

func (e *Engine) deliverLoop() {
	for d := range e.queue {
		e.deliver(d)
	}
}

func (e *Engine) later(after time.Duration, d delivery) {
	time.AfterFunc(after, func() {
		select {
		case e.queue <- d:
		default:
			e.logger.Error().Str("channel", d.channelID).Msg("The alert queue is full; a notice was dropped")
		}
	})
}

func (e *Engine) deliver(d delivery) {
	e.mu.RLock()
	live, ok := e.channels[d.channelID]
	var ch *NotificationChannel
	if ok {
		ch = copyChannel(live)
	}
	e.mu.RUnlock()
	if !ok || !ch.Enabled {
		return
	}
	now := e.now()
	if until, quiet := quietUntil(ch.QuietHours, now); quiet {
		e.later(until.Sub(now), d)
		return
	}
	if !e.allowSend(ch, now) {
		e.recordResult(d.channelID, now, fmt.Errorf("rate limit: %d an hour", ch.RateLimit))
		return
	}
	err := e.send(ch, d.msg)
	e.recordResult(d.channelID, now, err)
	if err != nil {
		e.logger.Error().Err(err).Str("channel", ch.Name).Int("try", d.try+1).Msg("Failed to send an alert")
		if d.try < len(e.retryDelays) {
			d.try++
			e.later(e.retryDelays[d.try-1], d)
		}
	}
}

// allowSend counts the channel's sends in the last hour against its limit.
func (e *Engine) allowSend(ch *NotificationChannel, now time.Time) bool {
	if ch.RateLimit <= 0 {
		return true
	}
	e.sendsMu.Lock()
	defer e.sendsMu.Unlock()
	var recent []time.Time
	for _, t := range e.sends[ch.ID] {
		if now.Sub(t) < time.Hour {
			recent = append(recent, t)
		}
	}
	if len(recent) >= ch.RateLimit {
		e.sends[ch.ID] = recent
		return false
	}
	e.sends[ch.ID] = append(recent, now)
	return true
}

func (e *Engine) recordResult(channelID string, at time.Time, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ch, ok := e.channels[channelID]
	if !ok {
		return
	}
	ch.LastUsed = &at
	ch.LastError = ""
	if err != nil {
		ch.LastError = err.Error()
	}
}

// quietUntil says whether now is in the quiet hours, and when they end.
func quietUntil(qh *QuietHours, now time.Time) (time.Time, bool) {
	if qh == nil || !qh.Enabled {
		return time.Time{}, false
	}
	if qh.Weekends && (now.Weekday() == time.Saturday || now.Weekday() == time.Sunday) {
		return time.Time{}, false
	}
	start, err1 := time.Parse("15:04", qh.StartTime)
	end, err2 := time.Parse("15:04", qh.EndTime)
	if err1 != nil || err2 != nil {
		return time.Time{}, false
	}
	at := func(t time.Time, day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	}
	s, en := at(start, now), at(end, now)
	if !en.After(s) { // over midnight
		if !now.Before(s) {
			return en.AddDate(0, 0, 1), true
		}
		if now.Before(en) {
			return en, true
		}
		return time.Time{}, false
	}
	if !now.Before(s) && now.Before(en) {
		return en, true
	}
	return time.Time{}, false
}
