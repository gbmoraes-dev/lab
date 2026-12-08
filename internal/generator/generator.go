package generator

import (
	"math/rand/v2"
	"slices"
	"worker/internal/orchestrator"
)

const maxChanges = 5

var intervals = []string{"2s", "3s", "5s", "10s"}

func Mutate(workers []orchestrator.Worker, random *rand.Rand) []string {
	if len(workers) == 0 {
		return nil
	}

	count := 1 + random.IntN(min(maxChanges, len(workers)))
	chosen := random.Perm(len(workers))[:count]
	slices.Sort(chosen)

	changes := make([]string, 0, count)
	for _, i := range chosen {
		changes = append(changes, mutate(&workers[i], random))
	}

	return changes
}

func mutate(w *orchestrator.Worker, random *rand.Rand) string {
	if w.Active() && random.IntN(2) == 0 {
		others := slices.DeleteFunc(slices.Clone(intervals), func(v string) bool { return v == w.Interval })
		w.Interval = others[random.IntN(len(others))]

		return w.Equipment + " interval=" + w.Interval
	}

	enabled := !w.Active()
	w.Enabled = &enabled

	if enabled {
		return w.Equipment + " enabled"
	}

	return w.Equipment + " disabled"
}
