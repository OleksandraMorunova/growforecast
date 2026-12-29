package planner

import "testing"

func ptr[T any](v T) *T { return &v }
func TestCalculateUsesHistoricalData(t *testing.T) {
	res, errs := Calculate(Input{PlantID: 1, TargetQuantity: 500, RequiredAt: "2027-06-01"}, Data{HistoricalYield: ptr(.812), HistoricalGrowDays: ptr(116), DefaultGrowDays: 90})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if res.RequiredStartQuantity != 616 {
		t.Errorf("quantity=%d", res.RequiredStartQuantity)
	}
	if res.RecommendedStartAt != "2027-02-05" {
		t.Errorf("date=%s", res.RecommendedStartAt)
	}
	if res.YieldSource != "historical" || res.GrowDaysSource != "historical" {
		t.Errorf("sources=%s/%s", res.YieldSource, res.GrowDaysSource)
	}
}
func TestCalculateFallsBackToEstimateAndPlantDefault(t *testing.T) {
	res, errs := Calculate(Input{PlantID: 1, TargetQuantity: 80, RequiredAt: "2027-04-11", YieldEstimate: ptr(.8)}, Data{DefaultGrowDays: 100})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if res.RequiredStartQuantity != 100 || res.YieldSource != "user_estimate" || res.GrowDaysSource != "plant_default" {
		t.Fatalf("unexpected result: %+v", res)
	}
}
func TestCalculateNeedsYieldData(t *testing.T) {
	_, errs := Calculate(Input{PlantID: 1, TargetQuantity: 80, RequiredAt: "2027-04-11"}, Data{DefaultGrowDays: 100})
	if errs["yield_estimate"] == "" {
		t.Fatal("expected missing yield error")
	}
}
