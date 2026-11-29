package main

import (
	"math/rand"
	"testing"

	"github.com/SamSoupSauce/project-engine/pkg/props"
)

func TestPickRandomLampPartsVariesBodiesAndRespectsSockets(t *testing.T) {
	cat, err := props.LoadLampCatalog("../../assets/lamps/catalog.json")
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	rng := rand.New(rand.NewSource(11))
	used := map[string]bool{}
	for i := 0; i < len(cat.Bodies); i++ {
		bodyID, shadeID, bulbID := pickRandomLampParts(cat, rng, used)
		body, ok := cat.Body(bodyID)
		if !ok {
			t.Fatalf("unknown body %q", bodyID)
		}
		if used[bodyID] {
			t.Fatalf("body %q reused before all variants were used", bodyID)
		}
		used[bodyID] = true
		if shadeID != "" {
			shade, ok := cat.Shade(shadeID)
			if !ok || !body.AcceptsShade(shade) {
				t.Fatalf("shade %q incompatible with %q", shadeID, bodyID)
			}
		}
		if bulbID != "" {
			bulb, ok := cat.Bulb(bulbID)
			if !ok || !body.AcceptsBulb(bulb) || bulb.Light == nil {
				t.Fatalf("bulb %q incompatible or unlit with %q", bulbID, bodyID)
			}
		}
	}
}
