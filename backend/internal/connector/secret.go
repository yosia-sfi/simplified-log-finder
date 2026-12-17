package connector

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveSecret reads a secret named by a Source_Binding's secret_ref: the name of an environment
// variable, or an absolute path to a secret file (DD-20). The value is read on every call so a
// rotated token needs no restart. Errors name the reference only, never a value.
func ResolveSecret(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("no secret name is set on the Source_Binding")
	}
	if filepath.IsAbs(ref) || strings.HasPrefix(ref, "/") {
		b, err := os.ReadFile(ref)
		if err != nil {
			return "", fmt.Errorf("secret file %q cannot be read", ref)
		}
		v := strings.TrimSpace(string(b))
		if v == "" {
			return "", fmt.Errorf("secret file %q is empty", ref)
		}
		return v, nil
	}
	v := strings.TrimSpace(os.Getenv(ref))
	if v == "" {
		return "", fmt.Errorf("secret %q is not set in the environment", ref)
	}
	return v, nil
}
