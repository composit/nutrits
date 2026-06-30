package nutrients

import "testing"

func TestRegistryHasAllTrackedNutrients(t *testing.T) {
	if len(Registry) != 15 {
		t.Fatalf("expected 15 nutrients, got %d", len(Registry))
	}
	for _, n := range Registry {
		if n.Key == "" || n.Label == "" || n.Unit == "" || n.Max <= 0 {
			t.Fatalf("incomplete nutrient entry: %+v", n)
		}
		if _, ok := ByKey[n.Key]; !ok {
			t.Fatalf("ByKey missing key %q", n.Key)
		}
	}
}

func TestValidateTargets(t *testing.T) {
	cases := []struct {
		name    string
		in      map[string]int
		wantErr bool
	}{
		{"nil allowed", nil, false},
		{"empty allowed", map[string]int{}, false},
		{"reasonable values", map[string]int{"calories": 2000, "protein_g": 150, "carbohydrates_g": 220, "fat_g": 60}, false},
		{"high-range micro allowed", map[string]int{"sodium_mg": 2300, "potassium_mg": 3500}, false},
		{"unknown key rejected", map[string]int{"unobtanium_mg": 5}, true},
		{"negative rejected", map[string]int{"calories": -1}, true},
		{"over cap rejected", map[string]int{"protein_g": 5000}, true},
		{"legacy carbs_g key rejected", map[string]int{"carbs_g": 200}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateTargets(c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("ValidateTargets(%+v) err=%v, wantErr=%v", c.in, err, c.wantErr)
			}
		})
	}
}
