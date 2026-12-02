package access

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeGrants is a mutable in-memory grant table, so tests can revoke between calls.
type fakeGrants struct {
	disabled map[string]bool
	member   map[string]bool // user|project|env
	unmask   map[string]bool
	proj     map[string]bool // user|project|role
	global   map[string]bool // user|role
	err      error
}

func newFake() *fakeGrants {
	return &fakeGrants{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, nil}
}
func (f *fakeGrants) Disabled(_ context.Context, u string) (bool, error) { return f.disabled[u], f.err }
func (f *fakeGrants) HasMembership(_ context.Context, u, p, e string) (bool, error) {
	return f.member[u+"|"+p+"|"+e], f.err
}
func (f *fakeGrants) HasUnmaskGrant(_ context.Context, u, p, e string) (bool, error) {
	return f.unmask[u+"|"+p+"|"+e], f.err
}
func (f *fakeGrants) HasProjectRole(_ context.Context, u, p, r string) (bool, error) {
	return f.proj[u+"|"+p+"|"+r], f.err
}
func (f *fakeGrants) HasAnyProjectRole(_ context.Context, u, r string) (bool, error) {
	for k, v := range f.proj {
		if v && strings.HasPrefix(k, u+"|") && strings.HasSuffix(k, "|"+r) {
			return true, f.err
		}
	}
	return false, f.err
}
func (f *fakeGrants) HasGlobalRole(_ context.Context, u, r string) (bool, error) {
	return f.global[u+"|"+r], f.err
}

func auth(g Grants, u string, a Action, p, e string) error {
	return Authorize(context.Background(), g, u, a, p, e)
}

func TestDefaultDeny(t *testing.T) {
	g := newFake()
	for _, a := range []Action{ActSearch, ActUnmask, ActAdminAccess, ActAdminBusiness, ActReadAudit, ActReadMetrics, Action("unknown")} {
		if err := auth(g, "u1", a, "bcas", "uat"); !errors.Is(err, ErrDenied) {
			t.Errorf("%s: err = %v, want denied", a, err)
		}
	}
	if err := auth(g, "", ActSearch, "bcas", "uat"); !errors.Is(err, ErrDenied) {
		t.Error("empty user must be denied")
	}
}

func TestMembershipIsPerEnvironment(t *testing.T) {
	g := newFake()
	g.member["u1|bcas|uat"] = true
	if err := auth(g, "u1", ActSearch, "bcas", "uat"); err != nil {
		t.Fatal(err)
	}
	if err := auth(g, "u1", ActSearch, "bcas", "rc"); !errors.Is(err, ErrDenied) {
		t.Fatal("RC must be denied")
	}
	if err := auth(g, "u1", ActSearch, "other", "uat"); !errors.Is(err, ErrDenied) {
		t.Fatal("other Project must be denied")
	}
}

func TestRevocationAppliesOnNextCall(t *testing.T) {
	g := newFake()
	g.member["u1|bcas|uat"] = true
	if err := auth(g, "u1", ActSearch, "bcas", "uat"); err != nil {
		t.Fatal(err)
	}
	delete(g.member, "u1|bcas|uat")
	if err := auth(g, "u1", ActSearch, "bcas", "uat"); !errors.Is(err, ErrDenied) {
		t.Fatal("revoked grant must be denied on the next call")
	}
}

func TestDisabledAccountDeniedEverywhere(t *testing.T) {
	g := newFake()
	g.member["u1|bcas|uat"] = true
	g.global["u1|pm"] = true
	g.disabled["u1"] = true
	for _, a := range []Action{ActSearch, ActReadMetrics} {
		if err := auth(g, "u1", a, "bcas", "uat"); !errors.Is(err, ErrDenied) {
			t.Errorf("%s: disabled account allowed", a)
		}
	}
}

func TestUnmaskNeedsBothMembershipAndGrant(t *testing.T) {
	g := newFake()
	g.unmask["u1|bcas|uat"] = true
	if err := auth(g, "u1", ActUnmask, "bcas", "uat"); !errors.Is(err, ErrDenied) {
		t.Fatal("unmask without membership must be denied")
	}
	g.member["u1|bcas|uat"] = true
	if err := auth(g, "u1", ActUnmask, "bcas", "uat"); err != nil {
		t.Fatal(err)
	}
}

func TestRolesAreSeparate(t *testing.T) {
	g := newFake()
	g.proj["u1|bcas|access_admin"] = true
	if err := auth(g, "u1", ActAdminAccess, "bcas", ""); err != nil {
		t.Fatal(err)
	}
	if err := auth(g, "u1", ActAdminBusiness, "bcas", ""); !errors.Is(err, ErrDenied) {
		t.Fatal("access_admin must not act as business_admin")
	}
	g.global["u2|system_architect"] = true
	if err := auth(g, "u2", ActReadAudit, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := auth(g, "u2", ActReadMetrics, "", ""); !errors.Is(err, ErrDenied) {
		t.Fatal("system_architect must not read pilot metrics")
	}
}

func TestStoreErrorIsNotAGrant(t *testing.T) {
	g := newFake()
	g.member["u1|bcas|uat"] = true
	g.err = errors.New("db down")
	err := auth(g, "u1", ActSearch, "bcas", "uat")
	if err == nil || errors.Is(err, ErrDenied) {
		t.Fatalf("a store error must surface as an error, not allow: %v", err)
	}
}
