package luabridge

import "testing"

func TestConstraintJointTranslateHookFiresOnJointTarget(t *testing.T) {
	bridge, _, world, _ := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoString(`
		local child = Engine.CreateGameObject("Joint Translate Child", { id = "jt_child" })
		local parent = Engine.CreateGameObject("Joint Translate Parent", { id = "jt_parent" })
		child:AddComponent("RigidBody", { body_type = 0, half_extents = { 0.25, 0.25, 0.25 } })
		parent:AddComponent("RigidBody", { body_type = 0, half_extents = { 0.25, 0.25, 0.25 } })

		JointTranslateListener = Component("JointTranslateListener", {
			count = 0,
			last_x = 0,
		}, {})

		function JointTranslateListener:JointTranslate(source_tc, position)
			self.count = self.count + 1
			self.last_x = position.x
			assert(source_tc ~= nil, "JointTranslate source transform missing")
		end

		local listener = parent:AddComponent("JointTranslateListener")
		local joint = child:AddComponent("Constraint", {
			kind = "slider",
			axis = { 0, 0, 1 },
		})
		assert(joint:Attach(parent), "constraint attach failed")
		child:GetComponent("Transform"):Translate(2, 0, 0)
		assert(listener.count == 1, "JointTranslate hook count = " .. tostring(listener.count))
		assert(listener.last_x == 2, "JointTranslate x = " .. tostring(listener.last_x))
	`); err != nil {
		t.Fatalf("JointTranslate hook test: %v", err)
	}
}
