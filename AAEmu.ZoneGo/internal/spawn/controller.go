package spawn

import "math"

type unitState uint8

const (
	vacant unitState = iota
	queued
	reserved
)

// Reserved means a population unit has been announced, including unresolved
// World replies. A group is one unit, not one unit per child. Release only when
// the caller's unit ownership is closed; no actor/group identity is inferred here.
type Controller struct {
	rules                            Rules
	queue                            *Queue
	units                            []unitState
	count                            int
	active                           bool
	lastObserved, lastAttempt, retry int64
	attemptOrder                     uint64
	inFlight                         Attempt
	attempting                       bool
	inFlightImmediate                bool
}

type Attempt struct {
	Key                int
	Token              uint64
	StartedMS, RetryMS int64
	ForceMinimum       bool
}
type Result uint8

const (
	Announced       Result = iota
	RetryShort             // Native common synchronous failure: 1 s.
	RetryDescriptor        // Native missing/invalid representative descriptor: 60 s.
	RetryPlacement         // Native invalid placement branch: 600 s.
)

type State struct {
	Active                                 bool
	Reserved, Queued, Vacant               int
	LastObservedMS, LastAttemptMS, RetryMS int64
	InFlight                               bool
}

func NewController(r Rules) (*Controller, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	q, err := NewQueue(r.Max)
	if err != nil {
		return nil, err
	}
	return &Controller{rules: r, queue: q, units: make([]unitState, r.Max)}, nil
}
func (s *Controller) State() State {
	return State{s.active, s.count, s.queue.Len(), len(s.units) - s.count - s.queue.Len(), s.lastObserved, s.lastAttempt, s.retry, s.attempting}
}
func (s *Controller) validNow(now int64) bool { return now >= s.lastObserved && now >= 0 }

// Activate rebuilds missing units, retaining already announced ownership. This
// avoids duplicate work when a late release arrived during inactivity. Retry is
// explicit: normal initialization uses 1000 ms, the native activate event 100 ms.
func (s *Controller) Activate(now, retryMS int64) error {
	if !s.validNow(now) || retryMS < 0 || retryMS > math.MaxInt32 || s.attempting {
		return ErrSchedule
	}
	s.queue.Clear()
	for key, state := range s.units {
		if state == reserved {
			continue
		}
		s.units[key] = queued
		_ = s.queue.Set(key, now, retryMS) // Capacity/inputs validated; Clear reset order.
	}
	s.active = true
	s.lastObserved = now
	return nil
}
func (s *Controller) Deactivate(now int64) error {
	if !s.validNow(now) || s.attempting {
		return ErrSchedule
	}
	s.queue.Clear()
	for key, state := range s.units {
		if state == queued {
			s.units[key] = vacant
		}
	}
	s.active = false
	s.lastObserved = now
	return nil
}

// ClearQueue preserves active and reserved units. Immediate native events clear
// work before calling Spawn, without rebuilding the ordinary queue.
func (s *Controller) ClearQueue(now int64) error {
	if !s.validNow(now) || s.attempting {
		return ErrSchedule
	}
	s.queue.Clear()
	for key, state := range s.units {
		if state == queued {
			s.units[key] = vacant
		}
	}
	s.lastObserved = now
	return nil
}

// SetActive changes only the active flag. Closing a one-shot event must not
// release any already announced ownership or reset the attempt throttle.
func (s *Controller) SetActive(now int64, active bool) error {
	if !s.validNow(now) || s.attempting {
		return ErrSchedule
	}
	s.active, s.lastObserved = active, now
	return nil
}

// BeginImmediate bypasses queue deadlines, hour and global retry gates, never
// the caller's maximum-minus-reservations budget. The explicit ClearQueue phase
// is required. Native SpawnAllOnce calls Spawn(force=1, retry=0) directly.
func (s *Controller) BeginImmediate(now int64) (Attempt, bool, error) {
	if !s.validNow(now) || s.attempting || s.queue.Len() != 0 {
		return Attempt{}, false, ErrSchedule
	}
	s.lastObserved = now
	if s.count >= s.rules.Max {
		return Attempt{}, false, nil
	}
	if s.attemptOrder == math.MaxUint64 {
		return Attempt{}, false, ErrSchedule
	}
	key := -1
	for i, state := range s.units {
		if state == vacant {
			key = i
			break
		}
	}
	if key < 0 {
		return Attempt{}, false, ErrSchedule
	}
	s.attemptOrder++
	a := Attempt{Key: key, Token: s.attemptOrder, StartedMS: now}
	s.lastAttempt, s.inFlight, s.attempting, s.inFlightImmediate = now, a, true, true
	return a, true, nil
}

// Begin applies the native global attempt throttle before the per-job deadline.
// A minimum deficit bypasses that deadline, never capacity, the throttle or the
// separate game-hour/activation gates. A blocked poll does not consume a job.
func (s *Controller) Begin(now int64, windowOpen bool) (Attempt, bool, error) {
	if !s.validNow(now) || s.attempting {
		return Attempt{}, false, ErrSchedule
	}
	if !s.active || !windowOpen || s.count >= s.rules.Max || now-s.lastAttempt < s.retry {
		s.lastObserved = now
		return Attempt{}, false, nil
	}
	job, exists := s.queue.Peek()
	force := s.count < s.rules.Min
	if !exists || !force && now < job.DueMS {
		s.lastObserved = now
		return Attempt{}, false, nil
	}
	if s.attemptOrder == math.MaxUint64 {
		return Attempt{}, false, ErrSchedule
	}
	s.attemptOrder++
	a := Attempt{job.Key, s.attemptOrder, now, job.RetryMS, force}
	s.lastAttempt = now
	s.lastObserved = now
	s.inFlight = a
	s.attempting = true
	return a, true, nil
}

// Finish is the synchronous preparation/announcement result, NOT the later
// World creation reply. Failed attempts retain the original front job. A success
// reserves capacity before World can return or another attempt can start.
func (s *Controller) Finish(a Attempt, result Result) error {
	if !s.attempting || a != s.inFlight || result > RetryPlacement {
		return ErrSchedule
	}
	if result == Announced {
		if !s.inFlightImmediate && s.units[a.Key] != queued || s.inFlightImmediate && s.units[a.Key] != vacant {
			return ErrSchedule
		}
		s.queue.Remove(a.Key)
		s.units[a.Key] = reserved
		s.count++
		s.retry = a.RetryMS
	} else {
		switch result {
		case RetryShort:
			s.retry = 1000
		case RetryDescriptor:
			s.retry = 60000
		case RetryPlacement:
			s.retry = 600000
		}
	}
	s.attempting = false
	s.inFlightImmediate = false
	s.inFlight = Attempt{}
	return nil
}

// Release returns exactly one unit to the queue after its entire ownership is
// closed. Pending/partially live group children must not call it early. It can
// queue work while inactive; only Activate/Begin may make that work runnable.
func (s *Controller) Release(key int, now int64, uniform float32) error {
	if key < 0 || key >= len(s.units) || s.units[key] != reserved || !s.validNow(now) || s.attempting {
		return ErrSchedule
	}
	delay, err := s.rules.DelayMS(uniform)
	if err != nil || now > math.MaxInt64-delay {
		return ErrSchedule
	}
	if err := s.queue.Set(key, now+delay, 1000); err != nil {
		return err
	}
	s.units[key] = queued
	s.count--
	s.lastObserved = now
	return nil
}

// NextJob exposes a value for replay/observation; callers cannot mutate storage.
func (s *Controller) NextJob() (Job, bool) { return s.queue.Peek() }

// ResetFront makes the earliest queued unit ready after a timed retirement.
// The Go heap remains sorted rather than reproducing an unsorted deque.
func (s *Controller) ResetFront(now int64) error {
	if !s.validNow(now) || s.attempting {
		return ErrSchedule
	}
	if job, ok := s.queue.Peek(); ok {
		if err := s.queue.Set(job.Key, now, job.RetryMS); err != nil {
			return err
		}
	}
	s.lastObserved = now
	return nil
}

// WakeMS lets the Zone index one wake-up per spawner, without polling every NPC.
// The separate game-hour gate is evaluated by the owning population policy.
func (s *Controller) WakeMS() (int64, bool, error) {
	if s.attempting {
		return 0, false, ErrSchedule
	}
	job, ok := s.queue.Peek()
	if !s.active || !ok || s.count >= s.rules.Max {
		return 0, false, nil
	}
	if s.lastAttempt > math.MaxInt64-s.retry {
		return 0, false, ErrSchedule
	}
	due := s.lastAttempt + s.retry
	if s.count >= s.rules.Min && job.DueMS > due {
		due = job.DueMS
	}
	if due < s.lastObserved {
		due = s.lastObserved
	}
	return due, true, nil
}
