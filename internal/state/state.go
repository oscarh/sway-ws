// Package state keeps per-project and per-output workspace history in a
// small JSON file.
package state

import (
	"slices"

	"github.com/oscarh/sway-ws/internal/wsname"
)

// recentMax bounds the per-project list of recently used workspaces.
const recentMax = 16

type Project struct {
	// Last is the workspace last focused in the project.
	Last string `json:"last,omitempty"`
	// Recent lists the project's workspaces, most recently focused first.
	Recent []string `json:"recent,omitempty"`
	// Layout is the workspace the project last showed on each output. It is
	// sticky: an output that now shows another project keeps its entry, so
	// opening the project brings it back there.
	Layout map[string]string `json:"layout,omitempty"`
}

// Output is the history of one output, for going back on that output only.
type Output struct {
	Cur  string `json:"cur,omitempty"`
	Prev string `json:"prev,omitempty"`
}

type State struct {
	Projects map[string]*Project `json:"projects"`
	Outputs  map[string]*Output  `json:"outputs,omitempty"`
	// Current is the project on the focused output.
	Current string `json:"current,omitempty"`
	// Recent lists projects, most recently focused first.
	Recent []string `json:"recent,omitempty"`
}

// View is what sway shows: the visible workspace on each output, and which
// output has the focus.
type View struct {
	Shown   map[string]string
	Focused string
}

// Workspace is the one on the focused output.
func (v View) Workspace() string {
	return v.Shown[v.Focused]
}

// OutputOf is the output showing ws, if any.
func (v View) OutputOf(ws string) (string, bool) {
	for _, o := range Outputs(v.Shown) {
		if v.Shown[o] == ws {
			return o, true
		}
	}
	return "", false
}

// Outputs are the keys of an output map, sorted, for a stable order.
func Outputs(m map[string]string) []string {
	res := make([]string, 0, len(m))
	for k := range m {
		res = append(res, k)
	}
	slices.Sort(res)
	return res
}

func New() *State {
	return &State{Projects: map[string]*Project{}, Outputs: map[string]*Output{}}
}

func (s *State) project(name string) *Project {
	if s.Projects == nil {
		s.Projects = map[string]*Project{}
	}
	p, ok := s.Projects[name]
	if !ok {
		p = &Project{}
		s.Projects[name] = p
	}
	if p.Layout == nil {
		p.Layout = map[string]string{}
	}
	return p
}

func (s *State) output(name string) *Output {
	if s.Outputs == nil {
		s.Outputs = map[string]*Output{}
	}
	o, ok := s.Outputs[name]
	if !ok {
		o = &Output{}
		s.Outputs[name] = o
	}
	return o
}

// Observe records what sway shows: the focused workspace for the project
// history, and every output's workspace for the output histories and the
// project layouts.
func (s *State) Observe(v View) {
	for _, out := range Outputs(v.Shown) {
		ws := v.Shown[out]
		if ws == "" {
			continue
		}
		o := s.output(out)
		if o.Cur != ws {
			o.Prev, o.Cur = o.Cur, ws
		}
		p := s.project(wsname.Parse(ws).Project)
		for other, w := range p.Layout {
			if w == ws && other != out {
				delete(p.Layout, other)
			}
		}
		p.Layout[out] = ws
	}

	ws := v.Workspace()
	if ws == "" {
		return
	}
	proj := wsname.Parse(ws).Project
	s.Current = proj
	if len(s.Recent) == 0 || s.Recent[0] != proj {
		s.Recent = slices.DeleteFunc(s.Recent, func(r string) bool { return r == proj })
		s.Recent = slices.Insert(s.Recent, 0, proj)
	}
	p := s.project(proj)
	p.Last = ws
	if len(p.Recent) == 0 || p.Recent[0] != ws {
		p.Recent = slices.DeleteFunc(p.Recent, func(r string) bool { return r == ws })
		p.Recent = slices.Insert(p.Recent, 0, ws)
		if len(p.Recent) > recentMax {
			p.Recent = p.Recent[:recentMax]
		}
	}
}

// valid reports whether ws still exists and still belongs to project; a
// rename can move a remembered workspace to another project.
func valid(ws, project string, names []string) bool {
	return ws != "" && slices.Contains(names, ws) && wsname.Parse(ws).Project == project
}

// ProjectTarget is where entering project should land: the workspace last
// used there, or its lowest-numbered workspace.
func (s *State) ProjectTarget(project string, names []string) (string, bool) {
	if p, ok := s.Projects[project]; ok && valid(p.Last, project, names) {
		return p.Last, true
	}
	if ws := wsname.InProject(names, project); len(ws) > 0 {
		return ws[0].Raw, true
	}
	return "", false
}

// Layout is the project's remembered layout, limited to workspaces that
// still exist in it.
func (s *State) Layout(project string, names []string) map[string]string {
	res := map[string]string{}
	if p, ok := s.Projects[project]; ok {
		for out, ws := range p.Layout {
			if valid(ws, project, names) {
				res[out] = ws
			}
		}
	}
	return res
}

// Candidates are the project's workspaces in the order to fall back on:
// most recently used first, then the rest by number.
func (s *State) Candidates(project string, names []string) []string {
	var res []string
	if p, ok := s.Projects[project]; ok {
		for _, ws := range p.Recent {
			if valid(ws, project, names) {
				res = append(res, ws)
			}
		}
	}
	for _, n := range wsname.InProject(names, project) {
		if !slices.Contains(res, n.Raw) {
			res = append(res, n.Raw)
		}
	}
	return res
}

// ToggleTarget is the workspace the output showed before the current one.
func (s *State) ToggleTarget(output string, names []string) (string, bool) {
	o, ok := s.Outputs[output]
	if !ok || o.Prev == "" || !slices.Contains(names, o.Prev) {
		return "", false
	}
	return o.Prev, true
}

// ProjectToggleTarget is the most recent project other than the current
// one. The home project is passed over, so a look at it does not come
// between the projects being toggled; it is used only when there is no
// other project.
func (s *State) ProjectToggleTarget(names []string, home string) (string, bool) {
	live := wsname.Projects(names)
	for _, p := range s.Recent {
		if p != s.Current && p != home && slices.Contains(live, p) {
			return p, true
		}
	}
	if s.Current != home {
		return home, true
	}
	return "", false
}

// HomeTarget is the project to open for the home key: home, or back from it
// to the project the project toggle would open.
func (s *State) HomeTarget(names []string, home string) (string, bool) {
	if s.Current == home {
		return s.ProjectToggleTarget(names, home)
	}
	return home, true
}

func (s *State) Rename(from, to string) {
	for _, p := range s.Projects {
		if p.Last == from {
			p.Last = to
		}
		for i, ws := range p.Recent {
			if ws == from {
				p.Recent[i] = to
			}
		}
		for out, ws := range p.Layout {
			if ws == from {
				p.Layout[out] = to
			}
		}
	}
	for _, o := range s.Outputs {
		if o.Cur == from {
			o.Cur = to
		}
		if o.Prev == from {
			o.Prev = to
		}
	}
}

// Prune drops projects that no longer have any workspaces so the file does
// not grow forever.
func (s *State) Prune(names []string) {
	live := wsname.Projects(names)
	for name := range s.Projects {
		if !slices.Contains(live, name) {
			delete(s.Projects, name)
		}
	}
	s.Recent = slices.DeleteFunc(s.Recent, func(p string) bool { return !slices.Contains(live, p) })
}
