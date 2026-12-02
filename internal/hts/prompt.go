package hts

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"
)

type Choice struct {
	Value string
	Label string
	Hint  string
}

type ListState struct {
	Cursor   int
	Selected map[int]bool
	Error    string
}

func canPrompt(flags GlobalFlags) bool {
	return !flags.Headless && !flags.JSON &&
		term.IsTerminal(int(os.Stdin.Fd())) &&
		term.IsTerminal(int(os.Stdout.Fd()))
}

func moveCursor(state ListState, delta, length int) ListState {
	if length == 0 {
		return state
	}
	state.Cursor = (state.Cursor + delta + length) % length
	state.Error = ""
	return state
}

func toggleAt(state ListState, index int) ListState {
	if state.Selected == nil {
		state.Selected = map[int]bool{}
	}
	next := map[int]bool{}
	for k, v := range state.Selected {
		next[k] = v
	}
	if next[index] {
		delete(next, index)
	} else {
		next[index] = true
	}
	state.Selected = next
	state.Error = ""
	return state
}

func toggleAll(state ListState, length int) ListState {
	all := len(state.Selected) == length
	next := map[int]bool{}
	if !all {
		for i := 0; i < length; i++ {
			next[i] = true
		}
	}
	state.Selected = next
	state.Error = ""
	return state
}

// windowRange returns a sliding [start,end) window that keeps cursor visible.
// If total <= capacity, returns 0,total. Capacity is clamped to at least 1 when total > 0.
func windowRange(cursor, total, capacity int) (start, end int) {
	if total <= 0 {
		return 0, 0
	}
	if capacity < 1 {
		capacity = 1
	}
	if total <= capacity {
		return 0, total
	}
	start = cursor - capacity/2
	if start < 0 {
		start = 0
	}
	end = start + capacity
	if end > total {
		end = total
		start = end - capacity
		if start < 0 {
			start = 0
		}
	}
	return start, end
}

func termHeight() int {
	_, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || h < 8 {
		return 24
	}
	return h
}

func toChoices(values []Choice) []Choice {
	out := make([]Choice, len(values))
	copy(out, values)
	for i := range out {
		if out[i].Label == "" {
			out[i].Label = out[i].Value
		}
	}
	return out
}

func question(q string) string { return out.Cyan("?") + " " + out.Bold(q) }
func answered(q, a string) string {
	return out.Green("✓") + " " + q + "  " + out.Cyan(a)
}

func controlFooter() []string {
	return []string{
		"",
		out.Dim("  ↑/↓ to move"),
		out.Dim("  space to toggle"),
		out.Dim("  enter for next step"),
		out.Dim("  ctrl+c to cancel"),
	}
}

func interact(render func() []string, onKey func(keyEvent) (bool, any), summary func(any) string) (any, error) {
	s := newScreen()
	if err := s.enter(); err != nil {
		return nil, err
	}
	draw := func() { s.draw(append(append([]string{}, render()...), controlFooter()...)) }
	draw()
	for {
		k, err := readKey(s.in)
		if err != nil {
			s.clear()
			s.leave()
			return nil, err
		}
		if k.ctrl && k.name == "c" {
			s.clear()
			s.leave()
			fmt.Fprintln(os.Stdout)
			return nil, htsErr("setup cancelled", "rerun `hts init` when ready", 130)
		}
		done, val := onKey(k)
		if done {
			s.clear()
			s.leave()
			fmt.Fprintln(os.Stdout, summary(val))
			return val, nil
		}
		draw()
	}
}

func askText(q, defaultValue string) (string, error) {
	value := ""
	v, err := interact(
		func() []string {
			shown := value
			if shown == "" {
				shown = out.Dim(defaultValue)
			}
			return []string{question(q) + " " + shown + out.Cyan("▏")}
		},
		func(k keyEvent) (bool, any) {
			if k.name == "return" {
				s := strings.TrimSpace(value)
				if s == "" {
					s = defaultValue
				}
				return true, s
			}
			if k.name == "backspace" && value != "" {
				r := []rune(value)
				value = string(r[:len(r)-1])
			} else if k.r != 0 && k.name != "escape" {
				value += string(k.r)
			}
			return false, nil
		},
		func(v any) string {
			s := v.(string)
			if s == "" {
				s = "(empty)"
			}
			return answered(q, s)
		},
	)
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

func askChoice(q string, choices []Choice, defaultValue string) (string, error) {
	items := toChoices(choices)
	cursor := 0
	for i, c := range items {
		if c.Value == defaultValue {
			cursor = i
			break
		}
	}
	state := ListState{Cursor: cursor, Selected: map[int]bool{}}
	v, err := interact(
		func() []string {
			lines := []string{question(q)}
			capacity := termHeight() - 1 - len(controlFooter()) - 2
			if capacity < 3 {
				capacity = 3
			}
			start, end := windowRange(state.Cursor, len(items), capacity)
			if start > 0 {
				lines = append(lines, out.Dim(fmt.Sprintf("  … %d more above", start)))
			}
			for i := start; i < end; i++ {
				c := items[i]
				mark := " "
				label := c.Label
				if i == state.Cursor {
					mark = out.Cyan(">")
					label = out.Cyan(label)
				}
				line := "  " + mark + " " + label
				if c.Hint != "" {
					line += "  " + out.Dim(c.Hint)
				}
				lines = append(lines, line)
			}
			if end < len(items) {
				lines = append(lines, out.Dim(fmt.Sprintf("  … %d more below", len(items)-end)))
			}
			return lines
		},
		func(k keyEvent) (bool, any) {
			switch {
			case k.name == "up" || k.r == 'k':
				state = moveCursor(state, -1, len(items))
			case k.name == "down" || k.r == 'j':
				state = moveCursor(state, 1, len(items))
			case k.name == "return":
				return true, items[state.Cursor].Value
			}
			return false, nil
		},
		func(v any) string {
			s := v.(string)
			for _, c := range items {
				if c.Value == s {
					return answered(q, c.Label)
				}
			}
			return answered(q, s)
		},
	)
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

func askMulti(q string, choices []Choice, defaults []string, min int) ([]string, error) {
	items := toChoices(choices)
	sel := map[int]bool{}
	for i, c := range items {
		for _, d := range defaults {
			if d == c.Value {
				sel[i] = true
			}
		}
	}
	state := ListState{Cursor: 0, Selected: sel}
	v, err := interact(
		func() []string {
			lines := []string{question(q)}
			capacity := termHeight() - 1 - len(controlFooter()) - 2
			if capacity < 3 {
				capacity = 3
			}
			start, end := windowRange(state.Cursor, len(items), capacity)
			if start > 0 {
				lines = append(lines, out.Dim(fmt.Sprintf("  … %d more above", start)))
			}
			for i := start; i < end; i++ {
				c := items[i]
				box := "[ ]"
				if state.Selected[i] {
					box = out.Green("[x]")
				}
				label := c.Label
				mark := " "
				if i == state.Cursor {
					mark = out.Cyan(">")
					label = out.Cyan(label)
				}
				line := "  " + mark + " " + box + " " + label
				if c.Hint != "" {
					line += "  " + out.Dim(c.Hint)
				}
				lines = append(lines, line)
			}
			if end < len(items) {
				lines = append(lines, out.Dim(fmt.Sprintf("  … %d more below", len(items)-end)))
			}
			if state.Error != "" {
				lines = append(lines, "  "+out.Yellow(state.Error))
			}
			return lines
		},
		func(k keyEvent) (bool, any) {
			switch {
			case k.name == "up" || k.r == 'k':
				state = moveCursor(state, -1, len(items))
			case k.name == "down" || k.r == 'j':
				state = moveCursor(state, 1, len(items))
			case k.name == "space":
				state = toggleAt(state, state.Cursor)
			case k.r == 'a':
				state = toggleAll(state, len(items))
			case k.name == "return":
				if len(state.Selected) < min {
					state.Error = "select at least " + strconv.Itoa(min)
					return false, nil
				}
				var vals []string
				for i, c := range items {
					if state.Selected[i] {
						vals = append(vals, c.Value)
					}
				}
				return true, vals
			}
			return false, nil
		},
		func(v any) string {
			vals := v.([]string)
			if len(vals) == 0 {
				return answered(q, "(none)")
			}
			var labels []string
			for _, x := range vals {
				lab := x
				for _, c := range items {
					if c.Value == x {
						lab = c.Label
					}
				}
				labels = append(labels, lab)
			}
			return answered(q, strings.Join(labels, ", "))
		},
	)
	if err != nil {
		return nil, err
	}
	return v.([]string), nil
}

func askYesNo(q string, defaultYes bool) (bool, error) {
	yes := defaultYes
	v, err := interact(
		func() []string {
			ys, ns := "Yes", "No"
			if yes {
				ys = out.Cyan(out.Bold("Yes"))
			} else {
				ns = out.Cyan(out.Bold("No"))
			}
			return []string{question(q) + "  " + ys + " / " + ns}
		},
		func(k keyEvent) (bool, any) {
			switch k.name {
			case "left", "right", "up", "down", "tab":
				yes = !yes
			case "return":
				return true, yes
			}
			if k.r == 'y' || k.r == 'Y' {
				return true, true
			}
			if k.r == 'n' || k.r == 'N' {
				return true, false
			}
			return false, nil
		},
		func(v any) string {
			if v.(bool) {
				return answered(q, "Yes")
			}
			return answered(q, "No")
		},
	)
	if err != nil {
		return false, err
	}
	return v.(bool), nil
}

func askSecret(q string) (string, error) {
	value := ""
	v, err := interact(
		func() []string {
			shown := out.Dim("(enter to skip)")
			if value != "" {
				n := len([]rune(value))
				if n > 24 {
					n = 24
				}
				shown = strings.Repeat("•", n)
			}
			return []string{question(q) + " " + shown}
		},
		func(k keyEvent) (bool, any) {
			if k.name == "return" {
				return true, strings.TrimSpace(value)
			}
			if k.name == "backspace" && value != "" {
				r := []rune(value)
				value = string(r[:len(r)-1])
			} else if k.r != 0 && k.name != "escape" {
				value += string(k.r)
			}
			return false, nil
		},
		func(v any) string {
			if v.(string) != "" {
				return answered(q, "saved")
			}
			return answered(q, "skipped")
		},
	)
	if err != nil {
		return "", err
	}
	return v.(string), nil
}
