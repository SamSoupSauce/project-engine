package materials

import "testing"

func TestTicket32CatalogHasSevenBaseMaterials(t *testing.T) {
	reg, err := LoadRegistry("../../assets/materials/catalog.json")
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	list := reg.List()
	if len(list) != 7 {
		t.Fatalf("expected 7 base materials, got %d", len(list))
	}
	for _, id := range []string{"wood", "metal_steel", "plastic_rigid", "rock_granite", "glass", "cloth", "ceramic"} {
		if _, ok := reg.Get(id); !ok {
			t.Fatalf("missing material %q", id)
		}
	}
}

func TestTicket32MaterialPropertiesAndTags(t *testing.T) {
	reg := Default()
	wood, ok := reg.Get("wood")
	if !ok {
		t.Fatal("wood missing")
	}
	if wood.Physics.Density != 500 {
		t.Fatalf("wood density = %v, want 500", wood.Physics.Density)
	}
	if !wood.HasCraftingTag("combustible") {
		t.Fatal("wood should be combustible")
	}
	if wood.HasCraftingTag("metal") {
		t.Fatal("wood should not be metal")
	}

	ceramic, ok := reg.Get("ceramic")
	if !ok {
		t.Fatal("ceramic missing")
	}
	if ceramic.Physics.Density <= 0 || ceramic.Physics.Restitution <= 0 {
		t.Fatalf("ceramic physics not populated: %+v", ceramic.Physics)
	}
	if !ceramic.HasCraftingTag("brittle") {
		t.Fatal("ceramic should be brittle")
	}
}

func TestTicket32LegacyAlias(t *testing.T) {
	cases := map[string]string{
		"metal_hollow": "metal_steel",
		"wood_light":   "wood",
		"ceramic":      "ceramic",
	}
	for in, want := range cases {
		if got := LegacyAlias(in); got != want {
			t.Fatalf("LegacyAlias(%q) = %q, want %q", in, got, want)
		}
	}
}
