package subscription

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Feature string

const (
	FeatureForecast             Feature = "forecast"
	FeatureProductionPlanner    Feature = "production_planner"
	FeatureHistoricalYield      Feature = "historical_yield"
	FeatureHistoricalGrowTime   Feature = "historical_grow_time"
	FeatureForecastDrilldown    Feature = "forecast_drilldown"
	FeatureCommitments          Feature = "commitments"
	FeatureShortageWarnings     Feature = "shortage_warnings"
	FeatureSpreadsheetImport    Feature = "spreadsheet_import"
	FeatureSpreadsheetExport    Feature = "spreadsheet_export"
	FeaturePublicAvailability   Feature = "public_availability"
	FeatureMultipleSites        Feature = "multiple_sites"
	FeatureSiteForecast         Feature = "site_forecast"
	FeatureCombinedSiteForecast Feature = "combined_site_forecast"
	FeatureSiteComparison       Feature = "site_comparison"
)

type Resource string

const (
	ResourceSites         Resource = "sites"
	ResourceUsers         Resource = "users"
	ResourcePlants        Resource = "plants"
	ResourceActiveBatches Resource = "active_batches"
)

type Definition struct {
	Code             string           `json:"code"`
	Name             string           `json:"name"`
	PriceMonthly     int              `json:"price_monthly"`
	MaxSites         int              `json:"max_sites"`
	MaxUsers         int              `json:"max_users"`
	MaxPlants        int              `json:"max_plants"`
	MaxActiveBatches int              `json:"max_active_batches"`
	Features         map[Feature]bool `json:"features"`
}

var ordered = []Definition{
	definition("free", "Free", 0, 1, 1, 20, 10), definition("grower", "Grower", 19, 1, 2, 500, 250, FeatureCommitments, FeatureShortageWarnings, FeatureSpreadsheetImport, FeatureSpreadsheetExport, FeaturePublicAvailability), definition("pro", "Pro", 29, 3, 5, 2000, 750, FeatureCommitments, FeatureShortageWarnings, FeatureSpreadsheetImport, FeatureSpreadsheetExport, FeaturePublicAvailability, FeatureMultipleSites, FeatureSiteForecast, FeatureCombinedSiteForecast), definition("business", "Business", 49, 10, 15, 10000, 2500, FeatureCommitments, FeatureShortageWarnings, FeatureSpreadsheetImport, FeatureSpreadsheetExport, FeaturePublicAvailability, FeatureMultipleSites, FeatureSiteForecast, FeatureCombinedSiteForecast, FeatureSiteComparison),
}

func definition(code, name string, price, sites, users, plants, batches int, extra ...Feature) Definition {
	features := map[Feature]bool{FeatureForecast: true, FeatureProductionPlanner: true, FeatureHistoricalYield: true, FeatureHistoricalGrowTime: true, FeatureForecastDrilldown: true}
	for _, f := range extra {
		features[f] = true
	}
	return Definition{code, name, price, sites, users, plants, batches, features}
}
func Definitions() []Definition { return ordered }
func DefinitionFor(code string) (Definition, bool) {
	for _, p := range ordered {
		if p.Code == code {
			return p, true
		}
	}
	return Definition{}, false
}
func NextPlan(code string) string {
	switch code {
	case "free":
		return "grower"
	case "grower":
		return "pro"
	case "pro":
		return "business"
	}
	return "business"
}
func RequiredPlan(feature Feature) string {
	for _, p := range ordered {
		if p.Features[feature] {
			return p.Code
		}
	}
	return ""
}
func (d Definition) Can(feature Feature) bool { return d.Features[feature] }
func (d Definition) Limit(resource Resource) int {
	switch resource {
	case ResourceSites:
		return d.MaxSites
	case ResourceUsers:
		return d.MaxUsers
	case ResourcePlants:
		return d.MaxPlants
	case ResourceActiveBatches:
		return d.MaxActiveBatches
	}
	return 0
}

type UsageItem struct {
	Current int `json:"current"`
	Limit   int `json:"limit"`
}
type State struct {
	Plan         Definition             `json:"plan"`
	Usage        map[Resource]UsageItem `json:"usage"`
	Features     map[Feature]bool       `json:"features"`
	BetaOverride bool                   `json:"beta_override"`
}
type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }
func (s *Service) State(ctx context.Context, nurseryID int64) (State, error) {
	var code, status string
	var sites, users, plants, batches int
	err := s.pool.QueryRow(ctx, `SELECT CASE WHEN sub.complimentary_plan IS NOT NULL AND sub.complimentary_expires_at>now() THEN sub.complimentary_plan ELSE sub.plan END,sub.status,(SELECT count(*) FROM sites WHERE nursery_id=$1),(SELECT count(*) FROM nursery_members WHERE nursery_id=$1),(SELECT count(*) FROM plants WHERE nursery_id=$1),(SELECT count(*) FROM production_batches WHERE nursery_id=$1 AND status IN ('growing','ready')) FROM subscriptions sub WHERE sub.nursery_id=$1`, nurseryID).Scan(&code, &status, &sites, &users, &plants, &batches)
	if err != nil {
		return State{}, err
	}
	d, ok := DefinitionFor(code)
	if !ok {
		return State{}, fmt.Errorf("unknown plan %q", code)
	}
	beta := status == "beta"
	features := make(map[Feature]bool, len(d.Features))
	for _, f := range allFeatures() {
		features[f] = d.Can(f)
	}
	return State{Plan: d, Usage: map[Resource]UsageItem{ResourceSites: {sites, d.MaxSites}, ResourceUsers: {users, d.MaxUsers}, ResourcePlants: {plants, d.MaxPlants}, ResourceActiveBatches: {batches, d.MaxActiveBatches}}, Features: features, BetaOverride: beta}, nil
}
func (s *Service) CanFeature(ctx context.Context, nurseryID int64, feature Feature) (State, bool, error) {
	state, err := s.State(ctx, nurseryID)
	if err != nil {
		return State{}, false, err
	}
	return state, state.BetaOverride || state.Features[feature], nil
}

func (s *Service) CanCreate(ctx context.Context, nurseryID int64, resource Resource) (State, bool, error) {
	state, err := s.State(ctx, nurseryID)
	if err != nil {
		return State{}, false, err
	}
	if state.BetaOverride {
		return state, true, nil
	}
	item := state.Usage[resource]
	return state, item.Current < item.Limit, nil
}
func allFeatures() []Feature {
	return []Feature{FeatureForecast, FeatureProductionPlanner, FeatureHistoricalYield, FeatureHistoricalGrowTime, FeatureForecastDrilldown, FeatureCommitments, FeatureShortageWarnings, FeatureSpreadsheetImport, FeatureSpreadsheetExport, FeaturePublicAvailability, FeatureMultipleSites, FeatureSiteForecast, FeatureCombinedSiteForecast, FeatureSiteComparison}
}
