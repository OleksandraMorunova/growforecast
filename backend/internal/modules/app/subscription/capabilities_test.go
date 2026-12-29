package subscription

import "testing"

func TestFinalPlanDefinitions(t *testing.T) {
	cases := []struct {
		code                                 string
		price, sites, users, plants, batches int
	}{{"free", 0, 1, 1, 20, 10}, {"grower", 19, 1, 2, 500, 250}, {"pro", 29, 3, 5, 2000, 750}, {"business", 49, 10, 15, 10000, 2500}}
	for _, c := range cases {
		p, ok := DefinitionFor(c.code)
		if !ok || p.PriceMonthly != c.price || p.MaxSites != c.sites || p.MaxUsers != c.users || p.MaxPlants != c.plants || p.MaxActiveBatches != c.batches {
			t.Errorf("bad definition for %s: %#v", c.code, p)
		}
	}
}
func TestFeatureInheritance(t *testing.T) {
	free, _ := DefinitionFor("free")
	grower, _ := DefinitionFor("grower")
	pro, _ := DefinitionFor("pro")
	business, _ := DefinitionFor("business")
	if !free.Can(FeatureForecast) || free.Can(FeatureCommitments) {
		t.Fatal("free features incorrect")
	}
	if !grower.Can(FeatureCommitments) || grower.Can(FeatureMultipleSites) {
		t.Fatal("grower features incorrect")
	}
	if !pro.Can(FeatureCombinedSiteForecast) || pro.Can(FeatureSiteComparison) {
		t.Fatal("pro features incorrect")
	}
	if !business.Can(FeatureSiteComparison) {
		t.Fatal("business features incorrect")
	}
}
