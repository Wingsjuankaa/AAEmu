package spawn

import "testing"

func TestImmediateAttemptsBypassThrottleAndRequireAnExplicitQueueClear(t *testing.T) {
	c, _ := NewController(Rules{Max: 2, DelayMin: 10, DelayMax: 10})
	c.Activate(0, 1000)
	a := begin(t, c, 0)
	c.Finish(a, Announced)
	if _, _, err := c.BeginImmediate(1); err == nil {
		t.Fatal("ordinary queue silently discarded")
	}
	c.ClearQueue(1)
	for failure := 0; failure < 10; failure++ {
		x, ready, err := c.BeginImmediate(1)
		if err != nil || !ready || x.RetryMS != 0 {
			t.Fatal(x, err)
		}
		if err = c.Finish(x, RetryShort); err != nil {
			t.Fatal(err)
		}
		if c.State().Reserved != 1 || c.State().Queued != 0 {
			t.Fatal(c.State())
		}
	}
	x, ready, err := c.BeginImmediate(1)
	if err != nil || !ready {
		t.Fatal(err)
	}
	if err = c.Finish(x, Announced); err != nil {
		t.Fatal(err)
	}
	if c.State().Reserved != 2 || c.State().RetryMS != 0 || c.State().LastAttemptMS != 1 {
		t.Fatal(c.State())
	}
	if _, ready, err = c.BeginImmediate(1); err != nil || ready {
		t.Fatal("maximum exceeded", err)
	}
	c.SetActive(2, false)
	if c.State().Reserved != 2 || c.State().Active {
		t.Fatal("one-shot shutdown released capacity", c.State())
	}
}
