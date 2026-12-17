package query

import "time"

// Proposal is the window the Finder shows the user when a vague time needs confirmation (Req 9.1).
// AssumedDate is true when the date was not given and had to be assumed. A manual Filter_Set always
// carries a full date-time in time.at, so it is false there; the natural-language path (Wave 5)
// will set it when the user only said "tadi sore" or a clock time.
type Proposal struct {
	Window      Window
	AssumedDate bool
}

// ProposeWindow returns at ± approx_window as the window to confirm, or false when time.at is not a
// full ISO-8601 date-time (then there is nothing to propose and the search needs a time window).
func ProposeWindow(fs FilterSet, p Params) (Proposal, bool) {
	t, err := time.Parse(time.RFC3339, fs.Time.At)
	if err != nil {
		return Proposal{}, false
	}
	return Proposal{
		Window: Window{From: ToUTC(t.Add(-p.ApproxWindow)), To: ToUTC(t.Add(p.ApproxWindow))},
	}, true
}
