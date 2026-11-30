package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/oscarh/sway-ws/internal/ipc"
	"github.com/oscarh/sway-ws/internal/nav"
	"github.com/oscarh/sway-ws/internal/state"
	"github.com/oscarh/sway-ws/internal/wsname"
)

var version = "dev"

const usage = `usage: sway-ws <command>

  focus N         show workspace N of the current project on the focused
                  output
  move N          move the focused window to workspace N of the current project
  toggle          show the workspace the focused output showed before
  project-toggle [--home NAME]
                  open the most recent other project, passing over the
                  home project (default main)
  home [NAME]     open the home project (default main), or go back again
  pick            pick a workspace to show or a project to open, with wmenu
  pick-move       pick a project or workspace with wmenu and move the window there
  rename          rename the focused workspace
  label           change only the label of the focused workspace ("-" clears)
  nth N [--output OUT]
                  show the N-th workspace of the project on OUT there
                  (default: the focused output); for bar clicks
  other N [--output OUT]
                  open the N-th other project, alphabetically, as seen
                  from OUT; for bar clicks. "!NAME" means an output other
                  than NAME

  waybar          waybar module: current project, streamed; also signals
                  waybar (SIGRTMIN+8) to refresh the modules below
  waybar-ws N     waybar module: N-th workspace of the current project
  waybar-more N   waybar module: count of workspaces beyond the first N
  waybar-other N  waybar module: N-th other project
  version         print the version

Showing a workspace puts it on the focused output; opening a project brings
back its layout on all outputs. See the README.

Menus run wmenu unless SWAY_WS_MENU is set to a dmenu-compatible command,
which is run through sh with the prompt in SWAY_WS_PROMPT.
`

// The parent-death signal set for the waybar module only counts on the
// main thread, so main must stay there.
func init() {
	runtime.LockOSThread()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "sway-ws:", err)
		os.Exit(1)
	}
}

func run(cmd string, args []string) error {
	switch cmd {
	case "focus", "move":
		n, err := slotArg(args)
		if err != nil {
			return err
		}
		return withSession(func(s *session) error {
			ws := wsname.Slot(s.names, s.st.Current, n)
			if cmd == "move" {
				return s.move(ws)
			}
			return s.show(ws, s.view.Focused)
		})
	case "toggle":
		return withSession(func(s *session) error {
			if ws, ok := s.st.ToggleTarget(s.view.Focused, s.names); ok {
				return s.show(ws, s.view.Focused)
			}
			return nil
		})
	case "project-toggle":
		home := wsname.Main
		switch {
		case len(args) == 2 && args[0] == "--home":
			home = args[1]
		case len(args) != 0:
			return errors.New("usage: project-toggle [--home NAME]")
		}
		return withSession(func(s *session) error {
			if p, ok := s.st.ProjectToggleTarget(s.names, home); ok {
				return s.open(p, s.view.Focused)
			}
			return nil
		})
	case "home":
		home := wsname.Main
		switch len(args) {
		case 0:
		case 1:
			home = args[0]
		default:
			return errors.New("usage: home [NAME]")
		}
		return withSession(func(s *session) error {
			if p, ok := s.st.HomeTarget(s.names, home); ok {
				return s.open(p, s.view.Focused)
			}
			return nil
		})
	case "pick", "pick-move":
		return pick(cmd == "pick-move")
	case "rename":
		return rename()
	case "label":
		return label()
	case "nth":
		n, output, err := barArgs(args)
		if err != nil {
			return err
		}
		return withSession(func(s *session) error {
			out, project := s.on(output)
			ws := wsname.InProject(s.names, project)
			if n > len(ws) {
				return nil
			}
			return s.show(ws[n-1].Raw, out)
		})
	case "other":
		n, output, err := barArgs(args)
		if err != nil {
			return err
		}
		return withSession(func(s *session) error {
			out, project := s.on(output)
			others := wsname.Others(s.names, project)
			if n > len(others) {
				return nil
			}
			return s.open(others[n-1], out)
		})
	case "waybar":
		return waybarProject()
	case "waybar-ws", "waybar-more", "waybar-other":
		n, err := slotArg(args)
		if err != nil {
			return err
		}
		return waybarOnce(cmd, n)
	case "version":
		fmt.Println(version)
		return nil
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}
	return fmt.Errorf("unknown command %q\n%s", cmd, usage)
}

func slotArg(args []string) (int, error) {
	if len(args) != 1 {
		return 0, errors.New("expected exactly one workspace number")
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 {
		return 0, fmt.Errorf("invalid workspace number %q", args[0])
	}
	return n, nil
}

// barArgs parses "N [--output OUT]". Waybar does not tell click commands
// which bar they came from, so the bar config passes the output.
func barArgs(args []string) (int, string, error) {
	var output string
	if len(args) == 3 && args[1] == "--output" {
		output = args[2]
		args = args[:1]
	}
	n, err := slotArg(args)
	return n, output, err
}

// session holds the state lock for the duration of one command.
type session struct {
	conn  *ipc.Conn
	file  *state.File
	st    *state.State
	wss   []ipc.Workspace
	names []string
	// view is what sway showed when the command started.
	view state.View
}

func viewOf(wss []ipc.Workspace) state.View {
	v := state.View{Shown: map[string]string{}}
	for _, w := range wss {
		if w.Visible {
			v.Shown[w.Output] = w.Name
		}
		if w.Focused {
			v.Focused = w.Output
		}
	}
	return v
}

// withSession records what sway shows before and after the command, so
// switches made outside sway-ws (mouse, focus stealing) still end up in
// the history.
func withSession(fn func(*session) error) error {
	sock, err := ipc.SocketPath()
	if err != nil {
		return err
	}
	path, err := state.Path(sock)
	if err != nil {
		return err
	}
	conn, err := ipc.Dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	file, err := state.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	wss, err := conn.Workspaces()
	if err != nil {
		return err
	}
	s := &session{conn: conn, file: file, st: file.Load(), wss: wss, names: ipc.Names(wss), view: viewOf(wss)}
	s.st.Observe(s.view)

	fnErr := fn(s)

	if wss, err := conn.Workspaces(); err == nil {
		s.st.Observe(viewOf(wss))
		s.st.Prune(ipc.Names(wss))
	}
	return errors.Join(fnErr, file.Save(s.st))
}

// on resolves a bar's output selector, see ipc.OnOutput, to the output and
// the project it shows.
func (s *session) on(output string) (string, string) {
	if w, ok := ipc.OnOutput(s.wss, output); ok {
		return w.Output, wsname.Parse(w.Name).Project
	}
	return s.view.Focused, s.st.Current
}

// show puts ws on out and focuses it, see nav.Show.
func (s *session) show(ws, out string) error {
	return s.apply(nav.Show(s.st, s.names, s.view, ws, out))
}

// open opens project with its layout, see nav.Open.
func (s *session) open(project, out string) error {
	return s.apply(nav.Open(s.st, s.names, s.view, project, out))
}

// apply makes sway show want, in one command so the outputs switch
// together. Workspaces that change output are moved first; that can leave
// sway showing other workspaces on the outputs involved, so each output
// that changed, or that a workspace left, is then set explicitly, the
// focused one last.
func (s *session) apply(want state.View) error {
	where := map[string]string{}
	for _, w := range s.wss {
		where[w.Name] = w.Output
	}
	var cmds []string
	touched := map[string]string{}
	for _, o := range state.Outputs(want.Shown) {
		ws := want.Shown[o]
		if from, ok := where[ws]; ok && from != o {
			cmds = append(cmds, "workspace "+ipc.Quote(ws), "move workspace to output "+ipc.Quote(o))
			touched[from] = ""
		}
		if ws != s.view.Shown[o] {
			touched[o] = ""
		}
	}
	for _, o := range state.Outputs(touched) {
		if ws := want.Shown[o]; ws != "" && o != want.Focused {
			cmds = append(cmds, "focus output "+ipc.Quote(o), "workspace "+ipc.Quote(ws))
		}
	}
	cmds = append(cmds, "focus output "+ipc.Quote(want.Focused), "workspace "+ipc.Quote(want.Shown[want.Focused]))
	return s.conn.Command(strings.Join(cmds, "; "))
}

func (s *session) move(ws string) error {
	return s.conn.Command("move container to workspace " + ipc.Quote(ws))
}

// menu returns an empty string if the user aborted.
func menu(prompt string, items []string) (string, error) {
	cmd := exec.Command("wmenu", "-b", "-i", "-p", prompt)
	if custom := os.Getenv("SWAY_WS_MENU"); custom != "" {
		cmd = exec.Command("sh", "-c", custom)
		cmd.Env = append(os.Environ(), "SWAY_WS_PROMPT="+prompt)
	}
	cmd.Stdin = strings.NewReader(strings.Join(items, "\n") + "\n")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func currentNames() ([]ipc.Workspace, error) {
	conn, err := ipc.Dial()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.Workspaces()
}

// The menu runs before taking the state lock so that an open picker does not
// block other bindings.
func pick(moveWindow bool) error {
	wss, err := currentNames()
	if err != nil {
		return err
	}
	prompt := "workspace"
	if moveWindow {
		prompt = "move to"
	}
	var urgent []string
	for _, ws := range wss {
		if ws.Urgent {
			urgent = append(urgent, ws.Name)
		}
	}
	choice, err := menu(prompt, nav.PickItems(ipc.Names(wss), urgent))
	if err != nil || choice == "" {
		return err
	}
	return withSession(func(s *session) error {
		c := nav.PickTarget(s.st, s.names, choice)
		if c.Project != "" {
			if !moveWindow {
				return s.open(c.Project, s.view.Focused)
			}
			c.Workspace, _ = s.st.ProjectTarget(c.Project, s.names)
		}
		if c.Workspace == "" {
			return nil
		}
		if moveWindow {
			return s.move(c.Workspace)
		}
		return s.show(c.Workspace, s.view.Focused)
	})
}

func rename() error {
	wss, err := currentNames()
	if err != nil {
		return err
	}
	focused, ok := ipc.Focused(wss)
	if !ok {
		return nil
	}
	// Tab in wmenu copies the item into the input, which gives an editable
	// prefill of the current name.
	to, err := menu("rename "+focused.Name+" to", []string{focused.Name})
	if err != nil || to == "" {
		return err
	}
	return renameWorkspace(focused.Name, to)
}

func label() error {
	wss, err := currentNames()
	if err != nil {
		return err
	}
	focused, ok := ipc.Focused(wss)
	if !ok {
		return nil
	}
	n := wsname.Parse(focused.Name)
	text, err := menu("label for "+focused.Name+" (- clears)", []string{n.Label})
	if err != nil || text == "" {
		return err
	}
	if text == "-" {
		text = ""
	}
	return renameWorkspace(focused.Name, wsname.WithLabel(n, wsname.CleanLabel(text), ipc.Names(wss)))
}

func renameWorkspace(from, to string) error {
	if to == "" || to == from {
		return nil
	}
	return withSession(func(s *session) error {
		cmd := "rename workspace " + ipc.Quote(from) + " to " + ipc.Quote(to)
		if err := s.conn.Command(cmd); err != nil {
			return err
		}
		s.st.Rename(from, to)
		return nil
	})
}
