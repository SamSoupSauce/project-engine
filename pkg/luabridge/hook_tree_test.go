package luabridge

import "testing"

func TestCallHookTreeRecursesAndFiltersComponents(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()

	got, err := bridge.Execute(`
		local root = Engine.CreateGameObject("TreeRoot", { id = "tree_root" })
		local child = Engine.CreateGameObject("TreeChild", { id = "tree_child" })
		local grandchild = Engine.CreateGameObject("TreeGrandchild", { id = "tree_grand" })
		local plain = Engine.CreateGameObject("TreePlain", { id = "tree_plain" })
		root:AddChild(child)
		child:AddChild(grandchild)
		root:AddChild(plain)

		local TreeListener = Component("TreeListener", { hits = 0 }, {})
		function TreeListener:Ping()
			self.hits = self.hits + 1
		end
		local Other = Component("OtherListener", { hits = 0 }, {})
		function Other:Ping()
			self.hits = self.hits + 1
		end
		local r = root:AddComponent(TreeListener)
		local c = child:AddComponent(TreeListener)
		local g = grandchild:AddComponent(TreeListener)
		local o = plain:AddComponent(Other)

		local all = root:CallHookTree("Ping")
		local filtered = root:CallHookTree("Ping", { TreeListener })
		local strings = root:CallHookTree("Ping", { "TreeListener" })
		local other = root:CallHookTree("Ping", { Other })
		return table.concat({ all, filtered, strings, other,
			r.hits, c.hits, g.hits, o.hits }, ",")
	`)
	if err != nil {
		t.Fatalf("CallHookTree lua error: %v", err)
	}
	// all=4 nodes (TreeListener x3 + Other), class filter=3, string filter=3, Other filter=1.
	// TreeListener totals include the three matching calls; Other gets the all pass plus its filter.
	if got != "4,3,3,1,3,3,3,2" {
		t.Fatalf("CallHookTree result = %q, want 4,3,3,1,3,3,3,2", got)
	}
}
