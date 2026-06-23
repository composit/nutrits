package handlers

import (
	"testing"

	"github.com/mr_mattr/nutrits/server/models"
)

func ip(v int) *int { return &v }

func TestValidateTargets(t *testing.T) {
	cases := []struct {
		name    string
		in      *models.GoalTargets
		wantErr bool
	}{
		{"nil is allowed", nil, false},
		{"all nil fields allowed", &models.GoalTargets{}, false},
		{"reasonable values", &models.GoalTargets{Calories: ip(2000), ProteinG: ip(150), CarbsG: ip(220), FatG: ip(60)}, false},
		{"negative rejected", &models.GoalTargets{Calories: ip(-1)}, true},
		{"absurdly large rejected", &models.GoalTargets{Calories: ip(100000)}, true},
		{"macro over cap rejected", &models.GoalTargets{ProteinG: ip(5000)}, true},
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
