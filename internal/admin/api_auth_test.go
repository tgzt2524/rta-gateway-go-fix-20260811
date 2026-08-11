package admin

import "testing"

func TestValidateAuthConfigRequiresStrongSecret(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		valid  bool
	}{
		{name: "missing", secret: "", valid: false},
		{name: "too short", secret: "short-secret", valid: false},
		{name: "valid", secret: "0123456789abcdef0123456789abcdef", valid: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", test.secret)
			err := ValidateAuthConfig()
			if (err == nil) != test.valid {
				t.Fatalf("ValidateAuthConfig error = %v, valid = %v", err, test.valid)
			}
		})
	}
}

func TestGenerateTokenRejectsMissingSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := generateToken(1, "admin", "admin"); err == nil {
		t.Fatal("generateToken returned a token without JWT_SECRET")
	}
}
