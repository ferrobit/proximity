package server

import (
	"net"
	"strings"
	"sync"
	"time"
)

type loginGuard struct {
	mutex    sync.Mutex
	failures map[string]loginFailure
	now      func() time.Time
}

type loginFailure struct {
	count int
	until time.Time
	last  time.Time
}

const loginFreeFailures = 5
const loginLockout = time.Minute
const loginMaxLockout = time.Hour
const loginMemory = 24 * time.Hour
const loginPruneSize = 4096

func remoteHost(address string) string {
	if host, _, err := net.SplitHostPort(address); err == nil {
		return host
	}
	return address
}

func loginKeys(address string, name string) []string {
	return []string{"address " + address, "user " + strings.ToLower(strings.TrimSpace(name))}
}

func makeLoginGuard(now func() time.Time) *loginGuard {
	return &loginGuard{failures: map[string]loginFailure{}, now: now}
}

// NOTE: The first failures of an address or of a user name cost only the fixed delay; after
// loginFreeFailures every new failure locks both for loginLockout, doubled each time up to
// loginMaxLockout. A locked login is refused before the password is checked.
func (guard *loginGuard) locked(keys []string) time.Duration {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	result, now := time.Duration(0), guard.now()
	for _, key := range keys {
		if failure, found := guard.failures[key]; found && failure.until.After(now) {
			result = max(result, failure.until.Sub(now))
		}
	}
	return result
}

func (guard *loginGuard) fail(keys []string) (int, time.Duration) {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	now := guard.now()
	if len(guard.failures) >= loginPruneSize {
		guard.prune(now)
	}
	count, lockout := 0, time.Duration(0)
	for _, key := range keys {
		failure := guard.failures[key]
		if now.Sub(failure.last) > loginMemory {
			failure = loginFailure{}
		}
		failure.count++
		failure.last = now
		if extra := failure.count - loginFreeFailures; extra >= 0 {
			failure.until = now.Add(min(loginLockout<<min(extra, 16), loginMaxLockout))
		}
		guard.failures[key] = failure
		count = max(count, failure.count)
		lockout = max(lockout, failure.until.Sub(now))
	}
	return count, lockout
}

func (guard *loginGuard) succeed(keys []string) {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	for _, key := range keys {
		delete(guard.failures, key)
	}
}

func (guard *loginGuard) prune(now time.Time) {
	for key, failure := range guard.failures {
		if now.Sub(failure.last) > loginMemory || (failure.count < loginFreeFailures &&
			now.Sub(failure.last) > loginLockout) {
			delete(guard.failures, key)
		}
	}
}
