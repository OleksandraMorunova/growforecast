package auth

import "testing"

func TestValidLocale(t *testing.T) {
	tests := []struct {
		name   string
		locale *string
		valid  bool
	}{
		{name: "unset", valid: true},
		{name: "English", locale: localePointer("en"), valid: true},
		{name: "regional locale", locale: localePointer("pt-BR"), valid: true},
		{name: "unsupported", locale: localePointer("ru"), valid: false},
		{name: "empty", locale: localePointer(""), valid: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validLocale(test.locale); got != test.valid {
				t.Fatalf("validLocale() = %v, want %v", got, test.valid)
			}
		})
	}
}

func localePointer(value string) *string { return &value }
