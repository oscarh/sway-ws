package nav

import (
	"maps"

	"github.com/oscarh/sway-ws/internal/state"
	"github.com/oscarh/sway-ws/internal/wsname"
)

// Show is the view after showing ws on out and focusing it. Other outputs
// keep what they show, except one that showed ws: it gets the most recently
// used workspace of ws's project that is not on screen, or else what out
// showed before.
func Show(st *state.State, names []string, v state.View, ws, out string) state.View {
	return arrange(st, names, v, map[string]string{out: ws}, out)
}

// Open is the view after opening project from out: the whole project on
// screen. Its workspaces go back on the outputs they were last on, the last
// used one on out if it has no place, and every other output gets one of
// its remaining workspaces, most recently used first; only when the project
// runs out does an output keep what it shows. The focus goes to the last
// used workspace. A project without workspaces gets its first, on out.
func Open(st *state.State, names []string, v state.View, project, out string) state.View {
	target, ok := st.ProjectTarget(project, names)
	if !ok {
		return Show(st, names, v, wsname.Format(project, 1), out)
	}
	fixed := map[string]string{}
	for o, ws := range st.Layout(project, names) {
		if _, present := v.Shown[o]; present {
			fixed[o] = ws
		}
	}
	focus, ok := "", false
	for _, o := range state.Outputs(fixed) {
		if fixed[o] == target {
			focus, ok = o, true
		}
	}
	if !ok {
		fixed[out] = target
		focus = out
	}
	used := map[string]bool{}
	for _, ws := range fixed {
		used[ws] = true
	}
	rest := st.Candidates(project, names)
	for _, o := range state.Outputs(v.Shown) {
		if _, ok := fixed[o]; ok {
			continue
		}
		for len(rest) > 0 && used[rest[0]] {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			break
		}
		fixed[o] = rest[0]
		used[rest[0]] = true
	}
	return arrange(st, names, v, fixed, focus)
}

// arrange puts the fixed workspaces on their outputs. An output not in
// fixed whose workspace was taken by one that is gets a replacement.
func arrange(st *state.State, names []string, v state.View, fixed map[string]string, focus string) state.View {
	shown := maps.Clone(v.Shown)
	if shown == nil {
		shown = map[string]string{}
	}
	taken := map[string]bool{}
	var displaced []string
	for _, o := range state.Outputs(fixed) {
		if old := shown[o]; old != "" && old != fixed[o] {
			displaced = append(displaced, old)
		}
		shown[o] = fixed[o]
		taken[fixed[o]] = true
	}
	onScreen := func(ws string) bool {
		for _, w := range shown {
			if w == ws {
				return true
			}
		}
		return false
	}
	for _, o := range state.Outputs(shown) {
		ws := shown[o]
		if _, ok := fixed[o]; ok || !taken[ws] {
			continue
		}
		shown[o] = ""
		for _, c := range st.Candidates(wsname.Parse(ws).Project, names) {
			if !onScreen(c) {
				shown[o] = c
				break
			}
		}
		if shown[o] != "" {
			continue
		}
		for _, d := range displaced {
			if !onScreen(d) {
				shown[o] = d
				break
			}
		}
		if shown[o] == "" {
			delete(shown, o)
		}
	}
	return state.View{Shown: shown, Focused: focus}
}
