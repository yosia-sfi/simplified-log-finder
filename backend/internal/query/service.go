package query

import (
	"context"
	"errors"
	"time"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/connector"
)

// DefaultCap is the Step 1 Result_Cap. Lines beyond it are dropped and more_available is set.
const DefaultCap = 500

// ErrSourceBusy is raised when the Source reports too many concurrent searches (maps to 429).
var ErrSourceBusy = errors.New("source busy")

// Line is one log line in the search response, before Wave 3 parsing and masking.
type Line struct {
	Time   time.Time
	Source string
	Raw    string
}

// Source is the per-Source status in the response (contract A2 sources[]).
type Source struct {
	Name    string
	OK      bool
	Message *string
}

// Outcome is the result of running a search against the Source(s).
type Outcome struct {
	Sources       []Source
	Lines         []Line
	MoreAvailable bool
	Partial       bool
	NothingFound  bool
}

// Service runs a resolved Window against one Connector. The connector may be nil on the laptop
// phase when FINDER_FAKE_SOURCE is not set; the search then reports the Source as not available
// rather than crashing (D3). It grows a binding guard and Loki templates in Step 2.
type Service struct {
	conn connector.Connector
	cap  int
}

func NewService(c connector.Connector, cap int) *Service {
	if cap <= 0 {
		cap = DefaultCap
	}
	return &Service{conn: c, cap: cap}
}

func msg(s string) *string { return &s }

// Search runs the window against the Source and assembles the Outcome. Window maths has already
// happened in Resolve; this method only talks to the connector.
func (s *Service) Search(ctx context.Context, w Window, fs FilterSet) (Outcome, error) {
	name := "loki"
	if s.conn != nil {
		name = s.conn.Kind()
	}
	if s.conn == nil {
		return Outcome{
			Sources: []Source{{Name: name, OK: false, Message: msg("The log source is not available in this environment.")}},
			Lines:   []Line{},
			Partial: true,
		}, nil
	}

	res, err := s.conn.Query(ctx, connector.Query{
		Environment: fs.Environment,
		From:        w.From,
		To:          w.To,
		Limit:       s.cap + 1,
	})
	if err != nil {
		switch {
		case errors.Is(err, connector.ErrBusy):
			return Outcome{}, ErrSourceBusy
		case errors.Is(err, connector.ErrTimeout) || errors.Is(err, context.DeadlineExceeded):
			return Outcome{
				Sources: []Source{{Name: name, OK: false, Message: msg("The log source timed out.")}},
				Lines:   []Line{},
				Partial: true,
			}, nil
		default:
			return Outcome{}, err
		}
	}

	more := res.MoreAvailable
	src := res.Lines
	if len(src) > s.cap {
		src = src[:s.cap]
		more = true
	}
	lines := make([]Line, 0, len(src))
	for _, l := range src {
		lines = append(lines, Line{Time: l.Time, Source: name, Raw: l.Raw})
	}
	return Outcome{
		Sources:       []Source{{Name: name, OK: true}},
		Lines:         lines,
		MoreAvailable: more,
		Partial:       res.Partial,
		NothingFound:  len(lines) == 0,
	}, nil
}
