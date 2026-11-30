package state

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
)

var names = []string{"home:1", "home:2:fw", "home:3", "web:1", "web:2"}

// at is a single output, L, showing ws.
func at(ws string) View {
	return View{Shown: map[string]string{"L": ws}, Focused: "L"}
}

// two is outputs L and R, focus on the first named.
func two(l, r, focused string) View {
	return View{Shown: map[string]string{"L": l, "R": r}, Focused: focused}
}

func TestObserveTracksPerProject(t *testing.T) {
	s := New()
	s.Observe(at("home:1"))
	s.Observe(at("home:2:fw"))
	s.Observe(at("web:2"))
	s.Observe(at("web:1"))

	assert.Equal(t, s.Projects["home"].Last, "home:2:fw")
	assert.DeepEqual(t, s.Projects["home"].Recent, []string{"home:2:fw", "home:1"})
	assert.DeepEqual(t, s.Projects["web"].Recent, []string{"web:1", "web:2"})
	assert.Equal(t, s.Current, "web")
	assert.DeepEqual(t, s.Recent, []string{"web", "home"})
}

func TestObserveOutputHistory(t *testing.T) {
	s := New()
	s.Observe(two("home:1", "web:1", "L"))
	s.Observe(two("home:2:fw", "web:1", "L"))
	s.Observe(two("home:2:fw", "web:1", "R"))

	assert.DeepEqual(t, *s.Outputs["L"], Output{Cur: "home:2:fw", Prev: "home:1"})
	assert.DeepEqual(t, *s.Outputs["R"], Output{Cur: "web:1"})

	ws, ok := s.ToggleTarget("L", names)
	assert.Assert(t, ok)
	assert.Equal(t, ws, "home:1")
	_, ok = s.ToggleTarget("R", names)
	assert.Assert(t, !ok, "R has shown nothing else")
	_, ok = s.ToggleTarget("L", []string{"home:2:fw"})
	assert.Assert(t, !ok, "home:1 is gone")
}

func TestLayoutIsStickyPerOutput(t *testing.T) {
	s := New()
	s.Observe(two("home:1", "home:2:fw", "L"))
	// web takes over L for a while; home keeps its claim on L.
	s.Observe(two("web:1", "home:2:fw", "L"))
	assert.DeepEqual(t, s.Layout("home", names), map[string]string{"L": "home:1", "R": "home:2:fw"})
	assert.DeepEqual(t, s.Layout("web", names), map[string]string{"L": "web:1"})

	// A workspace is in the layout once, on the output it was last on.
	s.Observe(two("web:1", "home:1", "R"))
	assert.DeepEqual(t, s.Layout("home", names), map[string]string{"R": "home:1"})

	// Gone workspaces drop out.
	assert.DeepEqual(t, s.Layout("home", []string{"web:1"}), map[string]string{})
}

func TestCandidates(t *testing.T) {
	s := New()
	s.Observe(at("home:3"))
	s.Observe(at("home:1"))
	assert.DeepEqual(t, s.Candidates("home", names), []string{"home:1", "home:3", "home:2:fw"})
	assert.DeepEqual(t, s.Candidates("web", names), []string{"web:1", "web:2"})
}

func TestProjectTargetFallsBack(t *testing.T) {
	s := New()
	s.Observe(at("home:9"))

	ws, ok := s.ProjectTarget("home", names)
	assert.Assert(t, ok)
	assert.Equal(t, ws, "home:1")

	_, ok = s.ProjectTarget("gone", names)
	assert.Assert(t, !ok)
}

func TestRenameIntoOtherProjectIsIgnored(t *testing.T) {
	s := New()
	s.Observe(at("home:3"))
	s.Rename("home:3", "web:3")
	ws, ok := s.ProjectTarget("home", append(names, "web:3"))
	assert.Assert(t, ok)
	assert.Equal(t, ws, "home:1")
}

func TestRenameUpdatesHistory(t *testing.T) {
	s := New()
	s.Observe(two("home:1", "home:2:fw", "L"))
	s.Observe(two("home:3", "home:2:fw", "R"))
	s.Rename("home:2:fw", "home:2:db")
	all := []string{"home:1", "home:2:db", "home:3"}
	assert.DeepEqual(t, s.Layout("home", all), map[string]string{"L": "home:3", "R": "home:2:db"})
	assert.DeepEqual(t, s.Projects["home"].Recent, []string{"home:2:db", "home:1"})
	assert.Equal(t, s.Outputs["R"].Cur, "home:2:db")
}

func TestPrune(t *testing.T) {
	s := New()
	s.Observe(at("gone:1"))
	s.Observe(at("home:1"))
	s.Prune(names)
	_, ok := s.Projects["gone"]
	assert.Assert(t, !ok)
	_, ok = s.Projects["home"]
	assert.Assert(t, ok)
	assert.DeepEqual(t, s.Recent, []string{"home"})
}

func TestFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	f, err := Open(path)
	assert.NilError(t, err)
	s := f.Load()
	s.Observe(two("home:1", "web:1", "L"))
	assert.NilError(t, f.Save(s))
	assert.NilError(t, f.Close())

	f, err = Open(path)
	assert.NilError(t, err)
	defer f.Close()
	assert.DeepEqual(t, f.Load(), s)
}

func TestFileCorruptIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	assert.NilError(t, os.WriteFile(path, []byte("{nope"), 0o600))
	f, err := Open(path)
	assert.NilError(t, err)
	defer f.Close()
	assert.DeepEqual(t, f.Load(), New())
}

var withMain = slices.Concat(names, []string{"dev:1", "slack", "main:2"})

func TestProjectTogglePassesOverHome(t *testing.T) {
	s := New()
	s.Observe(at("home:3"))
	s.Observe(at("web:2"))
	s.Observe(at("slack"))

	// From home back to the latest other project.
	p, ok := s.ProjectToggleTarget(withMain, "main")
	assert.Assert(t, ok)
	assert.Equal(t, p, "web")

	// A look at home does not break toggling between web and home.
	s.Observe(at("web:2"))
	p, ok = s.ProjectToggleTarget(withMain, "main")
	assert.Assert(t, ok)
	assert.Equal(t, p, "home")
}

func TestProjectToggleFallsBackToHome(t *testing.T) {
	s := New()
	s.Observe(at("slack"))
	s.Observe(at("web:1"))
	p, ok := s.ProjectToggleTarget([]string{"web:1", "slack"}, "main")
	assert.Assert(t, ok)
	assert.Equal(t, p, "main")

	s.Observe(at("slack"))
	_, ok = s.ProjectToggleTarget([]string{"slack"}, "main")
	assert.Assert(t, !ok, "nowhere to go from home without other projects")
}

func TestHomeAndBack(t *testing.T) {
	s := New()
	s.Observe(at("dev:1"))
	s.Observe(at("web:2"))

	p, ok := s.HomeTarget(withMain, "main")
	assert.Assert(t, ok)
	assert.Equal(t, p, "main")

	s.Observe(at("slack"))
	p, ok = s.HomeTarget(withMain, "main")
	assert.Assert(t, ok)
	assert.Equal(t, p, "web", "back to where we were")
}

func TestOutputsSorted(t *testing.T) {
	assert.DeepEqual(t, Outputs(map[string]string{"R": "", "L": "", "M": ""}), []string{"L", "M", "R"})
}
