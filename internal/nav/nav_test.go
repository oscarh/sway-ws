package nav

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/oscarh/sway-ws/internal/state"
)

var names = []string{"web:1", "home:2:fw", "slack", "home:1"}

// at is a single output, L, showing ws.
func at(ws string) state.View {
	return state.View{Shown: map[string]string{"L": ws}, Focused: "L"}
}

func TestPickItems(t *testing.T) {
	assert.DeepEqual(t, PickItems(names, nil), []string{
		"home", "main", "web",
		"home:1", "home:2:fw", "slack", "web:1",
	})
}

func TestPickItemsUrgentFirst(t *testing.T) {
	assert.DeepEqual(t, PickItems(names, []string{"web:1", "home:2:fw"}), []string{
		"! home:2:fw", "! web:1",
		"home", "main", "web",
		"home:1", "slack",
	})
}

func TestPickTarget(t *testing.T) {
	st := state.New()
	st.Observe(at("home:2:fw"))
	st.Observe(at("web:1"))

	ws := func(w string) Choice { return Choice{Workspace: w} }
	proj := func(p string) Choice { return Choice{Project: p} }
	cases := map[string]Choice{
		"":          {},
		"home:1":    ws("home:1"),
		"home":      proj("home"),
		"slack":     ws("slack"),
		"newws":     ws("web:2:newws"),
		"newproj:":  ws("newproj:1"),
		"home:":     proj("home"),
		"main":      proj("main"),
		"home:5:db": ws("home:5:db"),
		"  web ":    proj("web"),
		"! web:1":   ws("web:1"),
		"! nope":    ws("web:2:nope"),
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			assert.Equal(t, PickTarget(st, names, in), want)
		})
	}
}
