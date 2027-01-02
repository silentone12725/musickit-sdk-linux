package drm_test

import (
	"errors"
	"sync"
	"testing"
)

func (b *mockBackend) RefreshTokens() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refreshCalls++
	return b.refreshErr
}

func TestCallersThatArriveTogetherShareOneTokenRenewal(t *testing.T) {
	b := newMockBackend()
	m, _ := newUnitManager(t, b)
	if m.RefreshTokens() || b.refreshCalls != 0 {
		t.Fatal("a stopped backend must not be asked")
	}
	b.mu.Lock()
	b.running = true
	b.mu.Unlock()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if !m.RefreshTokens() {
				t.Error("renewal reported as failed")
			}
		})
	}
	wg.Wait()
	if b.refreshCalls != 1 {
		t.Fatalf("got %d renewals, want 1", b.refreshCalls)
	}
}

func TestAFailedTokenRenewalIsReportedAsFailed(t *testing.T) {
	b := newMockBackend()
	b.running, b.refreshErr = true, errors.New("no")
	m, _ := newUnitManager(t, b)
	for range 2 {
		if m.RefreshTokens() {
			t.Fatal("a failed renewal reported as done")
		}
	}
	if b.refreshCalls != 1 {
		t.Fatalf("got %d renewals, want the failure to stand for a minute", b.refreshCalls)
	}
}
