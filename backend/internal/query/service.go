package query

import (
	"context"
	"errors"
	"time"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/connector"
)

// DefaultCap is the Step 1 Result_Cap, used as a fallback when Params carries none. Lines beyond
// the cap are dropped and more_available is set.
const DefaultCap = 500

// ErrSourceBusy is raised when the Source reports too many concurrent searches (maps to 429).
// It stands in for the loki_concurrency limit until the real connector enforces it in Step 3.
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
// rather than crashing (D3). The real Loki connector swaps in at Step 3 with no handler change.
type Service struct {
	conn    connector.Connector
	factory SourceFactory
	cap     int
	reg     *Registry
}

// SourceFactory builds the connector for one enabled Source_Binding. The real Loki connector is
// built this way, so the address, login type and secret name come from the binding and the limits
// from the Project parameters. A factory is used only when no fixed connector is wired.
type SourceFactory func(b SourceBinding, p Params) (connector.Connector, error)

// NewServiceWithFactory builds a Service that creates its connector from the enabled Source_Binding.
func NewServiceWithFactory(f SourceFactory, cap int) *Service {
	s := NewService(nil, cap)
	s.factory = f
	return s
}

// NewService builds a Service. cap is the fallback Result_Cap used when a request carries no Params
// cap; the registry defaults to the built-in Loki template.
func NewService(c connector.Connector, cap int) *Service {
	if cap <= 0 {
		cap = DefaultCap
	}
	return &Service{conn: c, cap: cap, reg: DefaultRegistry()}
}

func msg(s string) *string { return &s }

// failedSource is the partial result for a Source that could not answer: it is named, it is not
// reported as "nothing found" (Req 14.3), and the text is fixed so it never carries a query,
// an address or a credential.
func failedSource(name, message string) Outcome {
	return Outcome{
		Sources: []Source{{Name: name, OK: false, Message: msg(message)}},
		Lines:   []Line{},
		Partial: true,
	}
}

// Search renders the Filter_Set into a bounded, binding-guarded query and runs it against the
// Source, assembling the Outcome. Window maths has already happened in Resolve. The renderer
// injects the binding's selectors and escapes every user value, and the binding guard refuses a
// query missing a selector (Req 4.2-4.3, property P-f); that refusal returns ErrBindingGuard.
func (s *Service) Search(ctx context.Context, w Window, fs FilterSet, b SourceBinding, p Params) (Outcome, error) {
	name := "loki"
	conn := s.conn
	if conn == nil && s.factory != nil && b.Endpoint != "" {
		c, err := s.factory(b, p)
		if err != nil {
			// A binding that cannot be turned into a connector (bad address, unsupported login
			// type) is reported as a failed Source, not a crash. The error text is not shown.
			return failedSource(name, "The log source is not set up correctly. Ask DevOps."), nil
		}
		conn = c
	}
	if conn != nil {
		name = conn.Kind()
	}
	if conn == nil {
		return Outcome{
			Sources: []Source{{Name: name, OK: false, Message: msg("The log source is not available in this environment.")}},
			Lines:   []Line{},
			Partial: true,
		}, nil
	}

	cap := p.ResultCap
	if cap <= 0 {
		cap = s.cap
	}

	rq, err := s.reg.Render(name, fs, b)
	if err != nil {
		// A binding-guard refusal (or an unknown template) must not run against the Source.
		return Outcome{}, err
	}

	res, err := conn.Query(ctx, connector.Query{
		Environment: fs.Environment,
		From:        w.From,
		To:          w.To,
		Selectors:   rq.Selectors,
		Expression:  rq.Expression,
		Limit:       cap + 1,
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
		case errors.Is(err, context.Canceled):
			return Outcome{}, err
		case errors.Is(err, connector.ErrSourceAuth):
			return failedSource(name, "The log source did not accept the Finder's credentials. Ask DevOps."), nil
		case errors.Is(err, connector.ErrSourceQuery):
			return failedSource(name, "The log source rejected the query."), nil
		case errors.Is(err, connector.ErrSourceUnavailable):
			return failedSource(name, "The log source is unavailable."), nil
		default:
			// Anything else (for example a secret that is not set) is shown as a failed Source with
			// fixed text. The error itself can name a secret or an address and is not passed on.
			return failedSource(name, "The log source could not be used. Ask DevOps."), nil
		}
	}

	more := res.MoreAvailable
	src := res.Lines
	if len(src) > cap {
		src = src[:cap]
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
