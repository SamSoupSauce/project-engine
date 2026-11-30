package luabridge

import (
	"testing"
)

func TestConstraintJointDisconnectedHookFiresWithReleasedGameObject(t *testing.T) {
	bridge, _, world, _ := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoString(`
		local parent = Engine.CreateGameObject("Joint Parent", { id = "jd_parent" })
		local child = Engine.CreateGameObject("Joint Child", { id = "jd_child" })
		parent:AddComponent("RigidBody", { body_type = 0, half_extents = { 1.0, 1.0, 1.0 } })
		child:AddComponent("RigidBody", { body_type = 2, mass = 1.0, half_extents = { 0.25, 0.25, 0.25 } })

		JointListener = Component("JointListener", {
			count = 0,
			last_child = "",
			last_parent = "",
			last_pull = nil,
		}, {
			JointDisconnected = { "GameObject", "GameObject", "table" },
		})

		function JointListener:JointDisconnected(child_obj, parent_obj, pull_vec)
			self.count = self.count + 1
			self.last_child = child_obj.id
			self.last_parent = parent_obj.id
			self.last_pull = pull_vec
		end

		local listener = child:AddComponent("JointListener")
		local joint = child:AddComponent("Constraint", {
			kind = "slider",
			axis = { 0, 0, 1 },
			break_force = 0.01,
			break_torque = 0.01,
		})
		assert(joint:Attach(parent), "constraint attach failed")
		assert(joint:Break() == true, "constraint break failed")
		assert(listener.count == 1, "JointDisconnected hook did not fire")
		assert(listener.last_child == "jd_child", "hook child = " .. tostring(listener.last_child))
		assert(listener.last_parent == "jd_parent", "hook parent = " .. tostring(listener.last_parent))
		assert(listener.last_pull ~= nil and listener.last_pull.z ~= nil, "hook pull vector missing")
	`); err != nil {
		t.Fatalf("JointDisconnected hook test: %v", err)
	}
}
