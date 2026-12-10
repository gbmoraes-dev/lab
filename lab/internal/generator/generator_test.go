package generator

import (
	"math/rand/v2"
	"slices"
	"testing"
	"worker/internal/equipment"
)

func TestPlanIsReproducible(t *testing.T) {
	list := []equipment.Equipment{
		{ID: "psa-01", Interval: "5s"},
		{ID: "psa-02", Interval: "5s", Enabled: true},
		{ID: "psa-03", Interval: "2s", Enabled: true},
	}
	plan := func() []Change { return Plan(list, rand.New(rand.NewPCG(7, 0))) }

	if first, second := plan(), plan(); len(first) == 0 || !slices.Equal(first, second) {
		t.Fatalf("got %v and %v", first, second)
	}
}
