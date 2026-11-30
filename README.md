# sway-ws

Two-level workspace navigation for sway: workspaces are grouped into
projects by name, and numbered within each project.

## Naming

Workspaces are named `<project>:<n>[:<label>]`, e.g. `app:1`,
`app:2:fw`. The number is the slot that `focus N` and `move N` address;
the label is only for reading. A project may also hold unnumbered
workspaces (`app:notes`).

A name without a colon (`slack`, or sway's default `1`) belongs to the
`main` project, so workspaces created outside the convention stay
reachable. Rename them with `sway-ws rename` to move them into a project.

The current project is always the one of the focused workspace.

## Commands

| Command          | Action                                                         |
|------------------|----------------------------------------------------------------|
| `focus N`        | Show slot N of the current project here (created if missing)   |
| `move N`         | Move the focused window to slot N of the current project       |
| `toggle`         | Show the workspace this output showed before                   |
| `project-toggle` | Open the previous project other than home                      |
| `home [NAME]`    | Open home (default `main`), or the previous project again      |
| `pick`           | wmenu over all projects and workspaces; show or open the choice |
| `pick-move`      | As `pick`, but move the focused window there                   |
| `rename`         | Rename the focused workspace (Tab copies the current name)     |
| `label`          | Change only the label of the focused workspace (`-` clears)    |
| `nth N`          | Show the N-th workspace of an output's project there (clicks)  |
| `other N`        | Open the N-th other project, alphabetically (bar clicks)       |
| `waybar`         | Waybar module: the current project, streamed                   |
| `waybar-ws N`    | Waybar module: the N-th workspace of the current project       |
| `waybar-more N`  | Waybar module: number of workspaces beyond the first N         |
| `waybar-other N` | Waybar module: the N-th other project                          |
| `version`        | Print the version                                              |

### Picker

Workspaces with an urgent window come first, marked `! ` (`! app:2:mail`),
so one in another project is easy to find; type `!` to list only those.
dmenu-style menus cannot colour single lines, hence the mark.

What is selected or typed in `pick` / `pick-move` resolves as:

- an existing workspace: that workspace
- an existing project: opened, see [Several outputs](#several-outputs)
- `proj:` (trailing colon): the same, or `proj:1` for a new project
- any other bare name: a new workspace in the current project, in its
  lowest free slot (`app:3:name`)
- anything else with a colon: created as typed

### Labels

`label` keeps the project and number and only changes the label:
`app:2:fw` becomes `app:2:db`, or `app:2` when cleared with `-`. A
cleared unnumbered workspace (`app:notes`) gets the lowest free slot.
Characters that sway's command parser treats specially are dropped.

### Menu

Menus use `wmenu -b -i`. Set `SWAY_WS_MENU` to any dmenu-compatible command
to replace it; it is run through `sh` and gets the prompt in
`SWAY_WS_PROMPT`, e.g.
`SWAY_WS_MENU='wofi --dmenu --insensitive --matching fuzzy --prompt "$SWAY_WS_PROMPT"'`.

## Several outputs

Each output shows a workspace of some project, and outputs need not show
the same project. The current project, which `focus N` uses, is the one on
the focused output. There are two ways to go somewhere:

| You do | What happens |
|---|---|
| Show a workspace: `focus N`, picking a workspace, `nth`, `toggle` | It comes to the focused output (for `nth`, the bar's output), and the focus stays there. Other outputs keep what they show. |
| ...when that workspace is on another output | That output gets the most recently used workspace of the same project that is not on screen, or else what the focused output showed before. Any further outputs are left alone. |
| Open a project: picking a project, `other`, `home`, `project-toggle` | The whole project comes on screen: its workspaces go back on the outputs they were last on, and every other output gets one of its remaining workspaces, most recently used first. Only when the project has fewer workspaces than there are outputs does an output keep what it shows. The focus goes to the workspace last used. |
| `toggle` | The focused output goes back to the workspace it showed before, of any project. |
| `move N`, `pick-move` | The window moves; you stay where you are. |

A project's layout is sticky per output: when another project takes over
an output for a while, the project still remembers its workspace there and
brings it back when opened. Workspaces that are gone, and outputs that are
not connected, are skipped. All changes to the outputs are made in a single
sway command, so they switch together.

### Home

One project is home, `main` unless given, meant for what is shared
between projects: chat, mail. `home` goes there, or back again.
`project-toggle` passes over it, so a look at home does not come between
the two projects being toggled; it goes home only when there is no other
project. `project-toggle --home NAME` must name the same home as `home`.

## State

There is no daemon. Each command records what sway shows, acts, records
it again, and writes the history to `$XDG_RUNTIME_DIR/sway-ws/<hash>.json`:
per project the last used workspace, the recently used ones and the layout;
per output the current and previous workspace; and the projects in order
of use. The file is keyed on `$SWAYSOCK`, so nested sway sessions are kept
apart, and it is locked while a command runs. Switches made outside sway-ws,
such as mouse clicks, are picked up by the next sway-ws command. The
history is gone after logout, like the workspaces it describes.

## Sway config

```
set $sp ~/.local/bin/sway-ws
bindsym $mod+1 exec $sp focus 1           # ... through 9
bindsym $mod+Shift+1 exec $sp move 1      # ... through 9
bindsym $mod+Tab exec $sp toggle
bindsym $mod+m exec $sp home
bindsym $mod+t exec $sp pick
bindsym $mod+Shift+t exec $sp pick-move
bindsym $mod+r exec $sp rename
bindsym $mod+n exec $sp label
```

## Waybar

The bar is one module for the project, one per workspace position, a
`+N` overflow module and one per other project, so that each can be
clicked and styled. Only the `waybar` module keeps running. On every
workspace change it sends its own waybar `SIGRTMIN+8`, and the other
modules, which run once per signal, refresh. With several bars in one
waybar process, a lock file makes only one module send the signal.

Each bar shows the project of the workspace on its own output, which
waybar passes to the modules in `WAYBAR_OUTPUT_NAME`. The workspace shown
on that output is marked `active`, or `focused` when the output has the
focus. Waybar does not pass the output to click commands, so `nth` and
`other` take `--output OUT` (`!NAME` meaning an output other than NAME), and
each bar needs its own module definitions; generate them rather than
writing them by hand.

Start the modules with `exec` so that waybar is their direct parent. The
`waybar` module then exits as soon as waybar does, through the kernel's
parent-death signal, and no shell is kept around per module.

```jsonc
"custom/sway-ws": {
    "exec": "exec $HOME/.local/bin/sway-ws waybar",
    "return-type": "json",
    "restart-interval": 1,
    "on-click": "$HOME/.local/bin/sway-ws pick"
},
"custom/sway-ws-1": {
    "exec": "exec $HOME/.local/bin/sway-ws waybar-ws 1",
    "return-type": "json",
    "interval": "once",
    "signal": 8,
    "on-click": "$HOME/.local/bin/sway-ws nth 1 --output eDP-1"
},
// ... one per position, then waybar-more and waybar-other N the same way
```

No other waybar module may use signal 8. `SIGRTMIN` depends on the C
library waybar was built with (34 with glibc, 35 with musl), so sway-ws
reads it from the running waybar: waybar handles `SIGRTMIN+1` to
`SIGRTMAX`, which `/proc/<pid>/status` shows. A module with nothing to show
prints empty text, which hides it.

CSS classes set by the modules:

| Module  | Classes                                                    |
|---------|------------------------------------------------------------|
| project | `project`                                                  |
| ws      | `ws`, plus one of `focused`, `active`, `visible`, `urgent` |
| more    | `ws more`, plus `urgent` if a hidden one is urgent         |
| other   | `other`, `first` on the first, plus `urgent` or `visible`  |

A workspace is urgent when sway marks it so: a native Wayland window that
requests activation (sway's default `focus_on_window_activation urgent`),
or an X11 window with the urgency hint.

## Build

```
make test
make install    # builds and installs to ~/.local/bin
```

The version is taken from `git describe --tags --always --dirty`.
