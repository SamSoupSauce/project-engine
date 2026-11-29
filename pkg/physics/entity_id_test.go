package physics

import "testing"

func TestEntityIDIsStableAndDistinguishesNames(t *testing.T) {
	a := EntityID("kitchen_toaster")
	b := EntityID("kitchen_toaster")
	c := EntityID("kitchen_kettle")
	if a == 0 {
		t.Fatal("EntityID returned 0")
	}
	if a != b {
		t.Fatalf("EntityID not stable: %d != %d", a, b)
	}
	if a == c {
		t.Fatalf("EntityID collision: %q and %q both map to %d", "kitchen_toaster", "kitchen_kettle", a)
	}
}
