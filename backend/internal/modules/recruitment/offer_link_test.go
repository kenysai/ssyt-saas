package recruitment

import "testing"

func TestMaskedPhone(t *testing.T) {
	tests := []struct {
		phone string
		want  string
	}{
		{"13712345678", "137****5678"},
		{"1234567", "123****"},
		{"123", "****"},
		{"", "****"},
	}

	for _, tt := range tests {
		if got := maskedPhone(tt.phone); got != tt.want {
			t.Errorf("maskedPhone(%q) = %q, want %q", tt.phone, got, tt.want)
		}
	}
}

func TestMidFourDigits(t *testing.T) {
	tests := []struct {
		phone string
		want  string
	}{
		{"13712345678", "1234"},
		{"1234567", "4567"},
		{"123", "123"},
		{"", ""},
	}

	for _, tt := range tests {
		if got := midFourDigits(tt.phone); got != tt.want {
			t.Errorf("midFourDigits(%q) = %q, want %q", tt.phone, got, tt.want)
		}
	}
}
