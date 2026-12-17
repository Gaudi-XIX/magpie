package gateway

import (
	"net/http"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A seat that fails now and then must not be rested a minute forever: an
// answer steps its failure count down one rung instead of clearing it, so
// the next failure climbs back to the rung it had.
func TestRestLadderStepsDownOnAnswer(t *testing.T) {
	c := candidate{p: provider.Provider{ID: "ladder", Key: "k", KeyName: "k", RestCap: 60}, model: "m1", rest: "ladder#k"}
	id, rid := c.restKey(), c.restID()
	t.Cleanup(func() {
		clearRest(id)
		clearRest(rid)
		routed.Lock()
		delete(routed.failures, id)
		delete(routed.failures, rid)
		routed.Unlock()
	})
	failures := func(k string) int {
		routed.Lock()
		defer routed.Unlock()
		return routed.failures[k]
	}
	climb := func(account, model int) {
		routed.Lock()
		routed.failures[id], routed.failures[rid] = account, model
		routed.Unlock()
	}
	body := []byte(`{"error":{"message":"upstream connect error","type":"api_error"}}`)

	climb(5, 5) // five failures in a row, by the account's and its model's count
	servedCandidate(c, 1)
	if n := failures(id); n != 4 {
		t.Fatalf("after an answer: %d failures, want 4", n)
	}
	if n := failures(rid); n != 4 {
		t.Fatalf("after an answer: %d of the model's own, want 4", n)
	}
	// and one rung further down each answer, until the count is gone
	for _, want := range []int{3, 2, 1, 0} {
		servedCandidate(c, 1)
		if n := failures(id); n != want {
			t.Fatalf("after another answer: %d failures, want %d", n, want)
		}
		if n := failures(rid); n != want {
			t.Fatalf("after another answer: %d of the model's own, want %d", n, want)
		}
	}

	// a seat that fails again after an answer climbs back to where it was,
	// not to the bottom of the ladder
	climb(5, 5)
	servedCandidate(c, 1) // down to 4
	s := &Server{}
	r := s.restAfter(c, http.StatusInternalServerError, http.Header{}, body)
	if r.Failures != 5 {
		t.Fatalf("failed again after an answer: %d failures, want 5", r.Failures)
	}
	if want := 16 * time.Minute; !restNear(time.Until(r.Until), want, 5*time.Second) {
		t.Fatalf("failed again after an answer: rests %v, want %v", time.Until(r.Until), want)
	}

	// a sibling model's answer steps the account's count down and leaves
	// the failing model's own where it was: that failure is the model's
	climb(5, 5)
	well := candidate{p: c.p, model: "m2", rest: c.rest}
	servedCandidate(well, 1)
	if n := failures(id); n != 4 {
		t.Fatalf("after a sibling's answer: %d failures, want 4", n)
	}
	if n := failures(rid); n != 5 {
		t.Fatalf("after a sibling's answer: %d of the model's own, want 5", n)
	}
}
