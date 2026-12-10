package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"worker/internal/equipment"
)

func TestStore(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	store, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)

	const id = "store-test"
	_ = store.Delete(ctx, id)

	if _, err := store.Create(ctx, equipment.Equipment{ID: id, Interval: "5s"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, equipment.Equipment{ID: id, Interval: "5s"}); !errors.Is(err, equipment.ErrExists) {
		t.Fatalf("got %v, want ErrExists", err)
	}

	const other = "store-test-update"
	const moved = "store-test-moved"
	_ = store.Delete(ctx, other)
	_ = store.Delete(ctx, moved)
	if _, err := store.Create(ctx, equipment.Equipment{ID: other, Interval: "5s"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = store.Delete(context.Background(), other)
		_ = store.Delete(context.Background(), moved)
	})

	if _, err := store.Update(ctx, other, equipment.Change{ID: id}); !errors.Is(err, equipment.ErrExists) {
		t.Fatalf("renaming onto an existing id: got %v, want ErrExists", err)
	}
	same, err := store.Update(ctx, other, equipment.Change{ID: other, Interval: "5s"})
	if err != nil || same.Revision != 0 {
		t.Fatalf("an unchanged update must not change the revision: %+v %v", same, err)
	}
	faster, err := store.Update(ctx, other, equipment.Change{Interval: "2s"})
	if err != nil || faster.Revision != 1 || faster.Interval != "2s" || faster.ID != other {
		t.Fatalf("interval update: %+v %v", faster, err)
	}
	renamed, err := store.Update(ctx, other, equipment.Change{ID: moved})
	if err != nil || renamed.ID != moved || renamed.Interval != "2s" || renamed.Revision != 2 {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	if _, err := store.Get(ctx, other); !errors.Is(err, equipment.ErrNotFound) {
		t.Fatalf("old name must be gone: got %v", err)
	}
	if _, err := store.Update(ctx, other, equipment.Change{Interval: "2s"}); !errors.Is(err, equipment.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}

	started, err := store.SetEnabled(ctx, id, true)
	if err != nil || started.Revision != 1 {
		t.Fatalf("start: %+v %v", started, err)
	}
	again, err := store.SetEnabled(ctx, id, true)
	if err != nil || again.Revision != 1 {
		t.Fatalf("starting twice must not change the revision: %+v %v", again, err)
	}

	stale := equipment.Report{ID: id, Revision: 0, Status: equipment.StatusStopped}
	fresh := equipment.Report{ID: id, Revision: 1, Status: equipment.StatusRunning}
	for _, tc := range []struct {
		report equipment.Report
		want   equipment.Status
	}{{stale, equipment.StatusPending}, {fresh, equipment.StatusRunning}} {
		if err := store.Report(ctx, []equipment.Report{tc.report}); err != nil {
			t.Fatal(err)
		}
		got, err := store.Get(ctx, id)
		if err != nil || got.Current().Status != tc.want {
			t.Fatalf("got %+v %v, want %s", got, err, tc.want)
		}
	}

	if err := store.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, id); !errors.Is(err, equipment.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}
