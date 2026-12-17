package identifier

import (
	"context"
	"errors"
	"testing"
)

type nopAudit struct{ n int }

func (a *nopAudit) Record(context.Context, string, string, string, string, map[string]any) error {
	a.n++
	return nil
}

func svc() (*Service, *nopAudit) {
	a := &nopAudit{}
	return NewService(NewMemStore(), a), a
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		i       Identifier
		field   string
		wantErr bool
	}{
		{"ok", Identifier{Type: "cif", Label: "CIF", LokiLabel: "customer_id", ValueFormat: `^\d{10}$`}, "", false},
		{"missing type", Identifier{Label: "CIF", LokiLabel: "customer_id"}, "type", true},
		{"missing label", Identifier{Type: "cif", LokiLabel: "customer_id"}, "label", true},
		{"missing loki_label", Identifier{Type: "cif", Label: "CIF"}, "loki_label", true},
		{"bad regex", Identifier{Type: "cif", Label: "CIF", LokiLabel: "x", ValueFormat: "("}, "value_format", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.i)
			if tc.wantErr {
				var inv *InvalidError
				if !errors.As(err, &inv) || inv.Field != tc.field {
					t.Fatalf("err = %v, want field %q", err, tc.field)
				}
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("err does not match ErrInvalid: %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
		})
	}
}

func TestCreateListUpdate(t *testing.T) {
	s, a := svc()
	ctx := context.Background()
	got, err := s.Create(ctx, "root", "bcas", Identifier{Type: "cif", Label: "CIF", LokiLabel: "customer_id"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == "" {
		t.Fatal("no id assigned")
	}
	lab := "Customer ID"
	up, err := s.Update(ctx, "root", "bcas", got.ID, Patch{Label: &lab})
	if err != nil {
		t.Fatal(err)
	}
	if up.Label != "Customer ID" || up.Type != "cif" {
		t.Fatalf("update = %+v", up)
	}
	list, _ := s.List(ctx, "bcas")
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
	if a.n != 2 {
		t.Fatalf("audited %d times, want 2", a.n)
	}
}

func TestDuplicateTypeRejected(t *testing.T) {
	s, _ := svc()
	ctx := context.Background()
	_, _ = s.Create(ctx, "root", "bcas", Identifier{Type: "cif", Label: "CIF", LokiLabel: "customer_id"})
	_, err := s.Create(ctx, "root", "bcas", Identifier{Type: "cif", Label: "Other", LokiLabel: "y"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestUpdateUnknownIsNotFound(t *testing.T) {
	s, _ := svc()
	_, err := s.Update(context.Background(), "root", "bcas", "nope", Patch{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestProjectIsolation(t *testing.T) {
	s, _ := svc()
	ctx := context.Background()
	made, _ := s.Create(ctx, "root", "bcas", Identifier{Type: "cif", Label: "CIF", LokiLabel: "customer_id"})
	if list, _ := s.List(ctx, "other"); len(list) != 0 {
		t.Fatalf("other project sees bcas rows: %+v", list)
	}
	if _, err := s.Update(ctx, "root", "other", made.ID, Patch{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-project update err = %v, want ErrNotFound", err)
	}
}
