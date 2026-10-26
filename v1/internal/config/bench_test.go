package config

import (
	"testing"
)

// BenchmarkConfig loads the example config: every option and two custom themes.
func BenchmarkConfig(b *testing.B) {
	for b.Loop() {
		if _, w := Load("../../../config.example.yaml"); len(w) != 0 {
			b.Fatal(w)
		}
	}
}
