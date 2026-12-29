package data

import (
	"bytes"
	"testing"
)

func TestXLSXRoundTrip(t *testing.T) {
	want := [][]string{{"record_type", "plant_name", "variety"}, {"plant", "Hydrangea", "Limelight"}}
	b, err := makeXLSX(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readXLSX(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[1]) < 3 || got[1][2] != "Limelight" {
		t.Fatalf("unexpected workbook rows: %#v", got)
	}
}
