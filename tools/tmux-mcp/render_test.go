package main

import (
	"bytes"
	"image/png"
	"testing"
)

func TestTruecolourBackground(t *testing.T) {
	data, err := render(t.Context(), []byte("\x1b[48;2;18;170;132m  \x1b[0m\n"), 9)
	if err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := image.At(4, 8).RGBA()
	if r>>8 != 18 || g>>8 != 170 || b>>8 != 132 {
		t.Fatalf("RGB = %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestCapturedTabStops(t *testing.T) {
	got, err := render(t.Context(), []byte("界\x1b[31ma\t│\x1b[0m\n"), 9)
	if err != nil {
		t.Fatal(err)
	}
	want, err := render(t.Context(), []byte("界\x1b[31ma     │\x1b[0m\n"), 9)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("captured tab moved the border")
	}
}

func TestPartiallyOverwrittenTab(t *testing.T) {
	got, err := render(t.Context(), []byte("title\t\t│"), 10)
	if err != nil {
		t.Fatal(err)
	}
	want, err := render(t.Context(), []byte("title    │"), 10)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("partial tab extended past pane width")
	}
}
