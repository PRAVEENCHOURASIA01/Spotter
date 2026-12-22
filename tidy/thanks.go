package tidy

import "time"

// thanks counts what the app has done, so it asks for support only after it has really helped.
type thanks struct {
	Sorted      int64 `json:"sorted"`
	Freed       int64 `json:"freed"`
	First       int64 `json:"first"`
	Later       int64 `json:"later"`
	AskedSorted int64 `json:"askedSorted"`
	AskedFreed  int64 `json:"askedFreed"`
	Done        bool  `json:"done"`
}

type Support struct {
	Sorted int64 `json:"sorted"`
	Freed  int64 `json:"freed"`
	Ask    bool  `json:"ask"`
	Done   bool  `json:"done"`
}

const (
	daysBeforeAsking = 3
	daysBetweenAsks  = 60
)

func (a *Auto) Support(now time.Time) Support {
	s, err := a.update(func(s *settings) error {
		if s.Thanks.First == 0 {
			s.Thanks.First = now.UnixMilli()
		}
		return nil
	})
	t := s.Thanks
	sorted, freed := int64(50), int64(1e9)
	if t.Later > 0 {
		sorted, freed = 200, 5e9
	}
	helped := t.Sorted-t.AskedSorted >= sorted || t.Freed-t.AskedFreed >= freed
	early := now.Before(time.UnixMilli(t.First).AddDate(0, 0, daysBeforeAsking)) || now.UnixMilli() < t.Later
	return Support{t.Sorted, t.Freed, err == nil && helped && !early && !t.Done, t.Done}
}

// Count adds to what the app has done for the user.
func (a *Auto) Count(sorted int, freed int64) {
	if sorted == 0 && freed == 0 {
		return
	}
	a.update(func(s *settings) error {
		s.Thanks.Sorted = max(s.Thanks.Sorted+int64(sorted), 0)
		s.Thanks.Freed += freed
		return nil
	})
}

// Answer remembers "Not now" for two months and "I've paid" for ever.
func (a *Auto) Answer(paid bool, now time.Time) error {
	_, err := a.update(func(s *settings) error {
		s.Thanks.Done = s.Thanks.Done || paid
		s.Thanks.Later = now.AddDate(0, 0, daysBetweenAsks).UnixMilli()
		s.Thanks.AskedSorted, s.Thanks.AskedFreed = s.Thanks.Sorted, s.Thanks.Freed
		return nil
	})
	return err
}
