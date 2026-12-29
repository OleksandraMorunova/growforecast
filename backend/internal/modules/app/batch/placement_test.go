package batch

import "testing"

func TestPlacementValidation(t *testing.T) {
	if fields := (PlacementInput{X: 4, Y: 5, Width: 40, Height: 30}).Validate(); len(fields) != 0 {
		t.Fatalf("valid placement rejected: %#v", fields)
	}
	if fields := (PlacementInput{X: 70, Y: 5, Width: 40, Height: 30}).Validate(); fields["width"] == "" {
		t.Fatalf("bed outside horizontal boundary accepted: %#v", fields)
	}
	if fields := (PlacementInput{X: 5, Y: 95, Width: 40, Height: 10}).Validate(); fields["height"] == "" {
		t.Fatalf("bed outside vertical boundary accepted: %#v", fields)
	}
}
