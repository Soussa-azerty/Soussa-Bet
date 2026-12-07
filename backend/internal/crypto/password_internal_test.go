package crypto

import (
	"testing"
	"time"
)

// With every slot taken, a hash waits; it runs as soon as one frees.
func TestHashesWaitForAFreeSlot(t *testing.T) {
	for range cap(argonSlots) {
		argonSlots <- struct{}{}
	}
	done := make(chan struct{})
	go func() { idKey([]byte("pw"), make([]byte, 16), 1, 64, 1, 32); close(done) }()
	select {
	case <-done:
		t.Fatal("hashed while every slot was taken")
	case <-time.After(100 * time.Millisecond):
	}
	<-argonSlots
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting after a slot freed")
	}
	for range cap(argonSlots) - 1 {
		<-argonSlots
	}
}
