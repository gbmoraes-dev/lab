package generator

import (
	"math/rand/v2"
	"slices"
	"worker/internal/equipment"
)

const maxChanges = 5

var intervals = []string{"2s", "3s", "5s", "10s"}

type Change struct {
	ID       string
	Action   string
	Interval string
}

func (c Change) String() string {
	if c.Action == "interval" {
		return c.ID + " interval=" + c.Interval
	}

	return c.ID + " " + c.Action
}

func Plan(list []equipment.Equipment, random *rand.Rand) []Change {
	if len(list) == 0 {
		return nil
	}

	count := 1 + random.IntN(min(maxChanges, len(list)))
	chosen := random.Perm(len(list))[:count]
	slices.Sort(chosen)

	changes := make([]Change, 0, count)
	for _, i := range chosen {
		changes = append(changes, change(list[i], random))
	}

	return changes
}

func change(e equipment.Equipment, random *rand.Rand) Change {
	if !e.Enabled {
		return Change{ID: e.ID, Action: "start"}
	}
	if random.IntN(2) == 0 {
		return Change{ID: e.ID, Action: "stop"}
	}

	others := slices.DeleteFunc(slices.Clone(intervals), func(v string) bool { return v == e.Interval })

	return Change{ID: e.ID, Action: "interval", Interval: others[random.IntN(len(others))]}
}
