package query

import "time"

// wib is the fixed Western Indonesia Time zone (UTC+7, no DST). The Finder takes WIB in and renders
// WIB out, but queries every Source in UTC (Req 8, design "Time handling"). The zone is fixed, never
// time.Local, so conversion is pure and reproducible on any host.
var wib = time.FixedZone("WIB", 7*3600)

// ToUTC converts a WIB datetime to UTC. It is the same instant rendered in UTC; its wall-clock
// fields are exactly 7 hours earlier than the WIB fields (property P-a: toUTC(t) == t − 7h).
func ToUTC(t time.Time) time.Time { return t.In(time.UTC) }

// ToWIB converts a UTC datetime to WIB. It is the same instant rendered in WIB (property P-a:
// toWIB(toUTC(t)) == t).
func ToWIB(t time.Time) time.Time { return t.In(wib) }
