package main

import (
	"math/rand"
	"testing"

	"github.com/SamSoupSauce/project-engine/pkg/props"
)

func TestPickRandomLampPartsForBodyVariesStylesAndRespectsSockets(t *testing.T) {
	cat, err := props.LoadLampCatalog("../../assets/lamps/catalog.json")
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	rng := rand.New(rand.NewSource(11))
	seenShades := map[string]bool{}
	for _, bodyID := range []string{"lamp_table_ceramic", "lamp_floor_steel", "lamp_pendant_brass"} {
		body, ok := cat.Body(bodyID)
		if !ok {
			t.Fatalf("unknown body %q", bodyID)
		}
		for i := 0; i < 24; i++ {
			shadeID, bulbID := pickRandomLampPartsForBody(cat, bodyID, rng)
			if shadeID == "" || bulbID == "" {
				t.Fatalf("%s missing random parts: shade=%q bulb=%q", bodyID, shadeID, bulbID)
			}
			shade, ok := cat.Shade(shadeID)
			if !ok || !body.AcceptsShade(shade) {
				t.Fatalf("shade %q incompatible with %q", shadeID, bodyID)
			}
			bulb, ok := cat.Bulb(bulbID)
			if !ok || !body.AcceptsBulb(bulb) || bulb.Light == nil {
				t.Fatalf("bulb %q incompatible or unlit with %q", bulbID, bodyID)
			}
			seenShades[shadeID] = true
		}
	}
	if len(seenShades) < 3 {
		t.Fatalf("random shade selection only saw %v", seenShades)
	}
}
