package handlers

import (
	"testing"

	"github.com/mr_mattr/nutrits/server/models"
)

func TestValidateTargets(t *testing.T) {
	cases := []struct {
		name    string
		in      models.GoalTargets
		wantErr bool
	}{
		{"nil is allowed", nil, false},
		{"empty map allowed", models.GoalTargets{}, false},
		{"reasonable values", models.GoalTargets{"calories": 2000, "protein_g": 150, "carbohydrates_g": 220, "fat_g": 60}, false},
		{"micros allowed", models.GoalTargets{"sodium_mg": 2300, "vitamin_c_mg": 90}, false},
		{"unknown key rejected", models.GoalTargets{"made_up": 1}, true},
		{"negative rejected", models.GoalTargets{"calories": -1}, true},
		{"over cap rejected", models.GoalTargets{"protein_g": 5000}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateTargets(c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("validateTargets(%+v) err=%v, wantErr=%v", c.in, err, c.wantErr)
			}
		})
	}
}
