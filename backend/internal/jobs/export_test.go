package jobs

import "time"

// SetLockTimings sets how often the leader pings and how long its lock session may stay idle, for a test; the
// returned func puts them back.
func SetLockTimings(ping, idle time.Duration) (restore func()) {
	oldPing, oldIdle := pingEvery, lockIdle
	pingEvery, lockIdle = ping, idle
	return func() { pingEvery, lockIdle = oldPing, oldIdle }
}
