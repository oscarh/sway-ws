package nav

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/oscarh/sway-ws/internal/state"
)

var all = []string{"home:1", "home:2", "home:3", "web:1", "web:2", "web:3", "dev:1"}

func view(focused string, shown ...string) state.View {
	v := state.View{Shown: map[string]string{}, Focused: focused}
	for i := 0; i < len(shown); i += 2 {
		v.Shown[shown[i]] = shown[i+1]
	}
	return v
}

func TestShowHiddenTouchesOnlyTheFocusedOutput(t *testing.T) {
	st := state.New()
	v := view("L", "L", "web:1", "R", "home:2")
	st.Observe(v)
	assert.DeepEqual(t, Show(st, all, v, "web:2", "L"), view("L", "L", "web:2", "R", "home:2"))
	// Another project's workspace mixes in on this output only.
	assert.DeepEqual(t, Show(st, all, v, "dev:1", "L"), view("L", "L", "dev:1", "R", "home:2"))
	// New workspaces too.
	assert.DeepEqual(t, Show(st, all, v, "web:9", "L"), view("L", "L", "web:9", "R", "home:2"))
}

func TestShowCurrentIsNoChange(t *testing.T) {
	st := state.New()
	v := view("L", "L", "web:1", "R", "home:2")
	assert.DeepEqual(t, Show(st, all, v, "web:1", "L"), v)
}

func TestStealGivesTheOtherOutputTheProjectsNext(t *testing.T) {
	st := state.New()
	st.Observe(view("L", "L", "home:3", "R", "web:2"))
	v := view("L", "L", "web:1", "R", "home:2")
	st.Observe(v)
	// home:3 is home's most recent workspace that is not on screen.
	assert.DeepEqual(t, Show(st, all, v, "home:2", "L"), view("L", "L", "home:2", "R", "home:3"))
}

func TestStealSwapsWhenTheProjectHasNoOther(t *testing.T) {
	names := []string{"home:1", "home:2", "web:1"}
	st := state.New()
	v := view("L", "L", "home:1", "R", "home:2")
	st.Observe(v)
	assert.DeepEqual(t, Show(st, names, v, "home:2", "L"), view("L", "L", "home:2", "R", "home:1"))

	// home:2 is hidden there, so it is home's next.
	assert.DeepEqual(t, Show(st, names, view("L", "L", "web:1", "R", "home:1"), "home:1", "L"),
		view("L", "L", "home:1", "R", "home:2"))
	// home has nothing else: swap.
	v = view("L", "L", "web:1", "R", "home:2")
	assert.DeepEqual(t, Show(st, []string{"home:2", "web:1"}, v, "home:2", "L"),
		view("L", "L", "home:2", "R", "web:1"))
}

func TestStealWithThreeOutputsLeavesTheThirdAlone(t *testing.T) {
	st := state.New()
	v := view("L", "L", "web:1", "M", "dev:1", "R", "home:2")
	st.Observe(v)
	assert.DeepEqual(t, Show(st, all, v, "home:2", "L"),
		view("L", "L", "home:2", "M", "dev:1", "R", "home:1"))
}

func TestOpenRestoresTheLayout(t *testing.T) {
	st := state.New()
	st.Observe(view("R", "L", "home:1", "R", "home:3"))
	v := view("L", "L", "web:1", "R", "dev:1")
	st.Observe(v)
	// Both outputs back, focus on the last used.
	assert.DeepEqual(t, Open(st, all, v, "home", "L"), view("R", "L", "home:1", "R", "home:3"))
}

func TestOpenKeepsStickyClaims(t *testing.T) {
	st := state.New()
	st.Observe(view("L", "L", "home:1", "R", "home:2"))
	// Mix in web on the left, then go on in home on the right.
	st.Observe(view("L", "L", "web:1", "R", "home:2"))
	v := view("R", "L", "web:1", "R", "home:3")
	st.Observe(v)
	assert.DeepEqual(t, Open(st, all, v, "home", "L"), view("R", "L", "home:1", "R", "home:3"))
}

func TestOpenFillsEveryOutput(t *testing.T) {
	st := state.New()
	st.Observe(view("L", "L", "home:3"))
	st.Observe(view("L", "L", "home:2"))
	v := view("L", "L", "web:1", "R", "dev:1")
	st.Observe(v)
	// No layout: the last used here, the next most recent on the other.
	assert.DeepEqual(t, Open(st, all, v, "home", "L"), view("L", "L", "home:2", "R", "home:3"))
	// Layout for one output only: the rest is filled.
	st.Observe(view("R", "L", "web:1", "R", "home:1"))
	assert.DeepEqual(t, Open(st, all, view("L", "L", "web:1", "R", "dev:1"), "home", "L"),
		view("R", "L", "home:2", "R", "home:1"))
	// A project with fewer workspaces than outputs leaves the rest alone.
	assert.DeepEqual(t, Open(st, all, v, "dev", "R"), view("R", "L", "web:1", "R", "dev:1"))
	assert.DeepEqual(t, Open(st, all, v, "new", "R"), view("R", "L", "web:1", "R", "new:1"))
}

func TestOpenFillsThreeOutputs(t *testing.T) {
	st := state.New()
	v := view("M", "L", "web:1", "M", "dev:1", "R", "web:2")
	assert.DeepEqual(t, Open(st, all, v, "home", "M"),
		view("M", "L", "home:2", "M", "home:1", "R", "home:3"))
}

func TestOpenSkipsDisconnectedOutputs(t *testing.T) {
	st := state.New()
	st.Observe(view("X", "L", "home:1", "X", "home:2"))
	v := view("L", "L", "web:1")
	// The last used workspace comes to the focused output.
	assert.DeepEqual(t, Open(st, all, v, "home", "L"), view("L", "L", "home:2"))
}

func TestOpenReplacesWhatItTakes(t *testing.T) {
	st := state.New()
	st.Observe(view("L", "L", "home:1", "R", "home:2"))
	// home:1 has wandered to the right; the layout still wants it left.
	v := view("L", "L", "web:1", "R", "home:1")
	st.Observe(view("L", "L", "web:1", "R", "home:2"))
	assert.DeepEqual(t, Open(st, all, v, "home", "L"), view("L", "L", "home:1", "R", "home:2"))
}
