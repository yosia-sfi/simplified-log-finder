package binding

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type spy struct{ actions []string }

func (s *spy) Record(_ context.Context, _, action, _, _ string, _ map[string]any) error {
	s.actions = append(s.actions, action)
	return nil
}

func good() Binding {
	return Binding{Environment: "uat", Kind: "loki", Endpoint: "https://loki.uat.example:3100", AuthType: "bearer",
		SecretRef: "FINDER_LOKI_UAT_TOKEN", Selectors: json.RawMessage(`{"namespace":"bcas-uat"}`), Limits: json.RawMessage(`{}`)}
}

func newSvc() (*Service, *MemStore, *spy) {
	ms := NewMemStore("bcas|uat")
	sp := &spy{}
	return NewService(ms, sp), ms, sp
}

func s(v string) *string { return &v }
func b(v bool) *bool     { return &v }

func TestCreatedBindingIsDisabledAndEnvironmentNotAvailable(t *testing.T) {
	svc, ms, sp := newSvc()
	in := good()
	in.Enabled = true // a caller cannot create an enabled binding
	out, err := svc.Create(context.Background(), "admin", "bcas", in)
	if err != nil || out.Enabled || out.ApprovedLead != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if ms.States["bcas|uat"] == "available" {
		t.Fatal("Environment must not become available on create")
	}
	if len(sp.actions) != 1 || sp.actions[0] != "binding.create" {
		t.Fatalf("audit = %v", sp.actions)
	}
}

func TestCannotEnableWithoutBothApprovals(t *testing.T) {
	svc, _, _ := newSvc()
	out, _ := svc.Create(context.Background(), "admin", "bcas", good())

	if _, err := svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{Enabled: b(true)}); !errors.Is(err, ErrNotApprove) {
		t.Fatalf("no approval: %v", err)
	}
	if _, err := svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{ApprovedBy: s("devops-1"), Enabled: b(true)}); !errors.Is(err, ErrNotApprove) {
		t.Fatalf("DevOps only: %v", err)
	}
	got, err := svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{ApprovedBy: s("devops-1"), ApprovedLead: s("Albert Rafer"), Enabled: b(true)})
	if err != nil || !got.Enabled || got.ApprovedAt == nil {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestEnablingMakesEnvironmentAvailableAndDisablingReverts(t *testing.T) {
	svc, ms, _ := newSvc()
	out, _ := svc.Create(context.Background(), "admin", "bcas", good())
	_, _ = svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{ApprovedBy: s("d"), ApprovedLead: s("lead"), Enabled: b(true)})
	if ms.States["bcas|uat"] != "available" {
		t.Fatal("expected available")
	}
	_, _ = svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{Enabled: b(false)})
	if ms.States["bcas|uat"] != "not_available" {
		t.Fatal("expected not_available")
	}
}

func TestChangingEndpointRevokesApproval(t *testing.T) {
	svc, _, _ := newSvc()
	out, _ := svc.Create(context.Background(), "admin", "bcas", good())
	_, _ = svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{ApprovedBy: s("d"), ApprovedLead: s("lead"), Enabled: b(true)})
	got, err := svc.Update(context.Background(), "admin", "bcas", out.ID, Patch{Endpoint: s("https://other.example:3100")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Enabled || got.ApprovedDevOps != "" || got.ApprovedAt != nil {
		t.Fatalf("approval must be cleared and binding disabled: %+v", got)
	}
}

func TestValidateRejectsSecretsAndBadInput(t *testing.T) {
	cases := map[string]func(*Binding){
		"credentials in URL":   func(x *Binding) { x.Endpoint = "https://user:pw@loki.example" },
		"not http":             func(x *Binding) { x.Endpoint = "ftp://loki.example" },
		"bad kind":             func(x *Binding) { x.Kind = "elastic" },
		"bad auth":             func(x *Binding) { x.AuthType = "magic" },
		"auth without ref":     func(x *Binding) { x.SecretRef = "" },
		"jwt as secret_ref":    func(x *Binding) { x.SecretRef = "eyJhbGciOiJIUzI1NiJ9.abc.def" },
		"bearer value as ref":  func(x *Binding) { x.SecretRef = "Bearer abc123" },
		"space in secret_ref":  func(x *Binding) { x.SecretRef = "my secret value" },
		"selectors not object": func(x *Binding) { x.Selectors = json.RawMessage(`[1]`) },
		"no environment":       func(x *Binding) { x.Environment = "" },
	}
	for name, mod := range cases {
		x := good()
		mod(&x)
		if err := Validate(x); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := Validate(good()); err != nil {
		t.Fatal(err)
	}
	none := good()
	none.AuthType, none.SecretRef = "none", ""
	if err := Validate(none); err != nil {
		t.Fatalf("auth none without ref: %v", err)
	}
}

func TestUnknownEnvironmentIsInvalid(t *testing.T) {
	svc, _, _ := newSvc()
	x := good()
	x.Environment = "prod"
	if _, err := svc.Create(context.Background(), "a", "bcas", x); !errors.Is(err, ErrInvalid) {
		t.Fatalf("%v", err)
	}
}
