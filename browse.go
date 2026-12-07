// The interactive browser: a list of dumps beside the selected dump.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// ---------- data ----------

type dump struct {
	path  string
	name  string
	when  time.Time
	tag   string
	lines []string
	lower []string // ASCII-lowercased copy of lines, same byte offsets
}

type match struct{ line, col int }

func loadDumps(dir string) ([]*dump, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*dump
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".txt") {
			continue
		}
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		info, _ := e.Info()
		var mod time.Time
		if info != nil {
			mod = info.ModTime()
		}
		d := &dump{path: p, name: name}
		d.when, d.tag = parseName(name, mod)

		text := ansi.Strip(string(data))
		text = strings.ReplaceAll(text, "\r", "")
		text = strings.ReplaceAll(text, "\t", "    ")
		text = strings.TrimRight(text, " \n")
		lines := strings.Split(text, "\n")
		for i, l := range lines {
			lines[i] = strings.TrimRight(l, " ")
		}
		d.lines = lines
		d.lower = make([]string, len(lines))
		for i, l := range lines {
			d.lower[i] = asciiLower(l)
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].when.Equal(out[j].when) {
			return out[i].when.After(out[j].when)
		}
		return out[i].name > out[j].name
	})
	return out, nil
}

// parseName reads names like 20261204-165412-clear-12345.txt
// or 20261204-165412-12345.txt.
func parseName(name string, mod time.Time) (time.Time, string) {
	base := strings.TrimSuffix(name, ".txt")
	when := mod
	if len(base) >= 15 {
		if t, err := time.ParseInLocation("20060102-150405", base[:15], time.Local); err == nil {
			when = t
		}
	}
	tag := ""
	if parts := strings.Split(base, "-"); len(parts) >= 4 {
		tag = parts[2]
	}
	return when, tag
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func hasUpper(s string) bool {
	for _, c := range s {
		if c >= 'A' && c <= 'Z' {
			return true
		}
	}
	return false
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

// ---------- styles ----------

var (
	stHeader   = lipgloss.NewStyle().Bold(true)
	stDim      = lipgloss.NewStyle().Faint(true)
	stSel      = lipgloss.NewStyle().Reverse(true)
	stTag      = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	stHits     = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	stMatch    = lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("3"))
	stCurMatch = lipgloss.NewStyle().Background(lipgloss.Color("3")).Foreground(lipgloss.Color("0")).Bold(true)
	stSep      = lipgloss.NewStyle().Faint(true)
	stKey      = lipgloss.NewStyle().Bold(true)
	stDel      = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
)

// ---------- model ----------

type model struct {
	dir   string
	dumps []*dump
	err   error

	visible []int           // indexes into dumps, as shown in the list
	hits    map[int][]match // per dump index, only while searching

	sel     int // index into visible
	listTop int
	offset  int // first content line shown
	cur     int // current match index in the selected dump

	query     string
	searching bool
	input     textinput.Model

	confirmDel bool   // waiting for y/n to delete the selected dump
	msg        string // one-off message shown in the status line

	w, h int
}

type execDone struct{}

func newModel(dir, query string) model {
	ti := textinput.New()
	ti.Prompt = "/"
	ti.Placeholder = "search all dumps"
	m := model{dir: dir, input: ti, w: 100, h: 30}
	m.dumps, m.err = loadDumps(dir)
	m.query = query
	m.input.SetValue(query)
	m.runSearch()
	m.selectFile(0)
	return m
}

func (m model) Init() tea.Cmd { return nil }

func (m model) listWidth() int {
	w := m.w / 3
	if w > 40 {
		w = 40
	}
	if w < 24 {
		w = 24
	}
	return w
}

func (m model) contentWidth() int { return max(m.w-m.listWidth()-3, 10) }
func (m model) bodyHeight() int   { return max(m.h-3, 1) }

func (m model) current() *dump {
	if len(m.visible) == 0 {
		return nil
	}
	return m.dumps[m.visible[m.sel]]
}

func (m model) currentHits() []match {
	if len(m.visible) == 0 || m.hits == nil {
		return nil
	}
	return m.hits[m.visible[m.sel]]
}

func (m *model) runSearch() {
	m.visible = m.visible[:0]
	m.hits = nil
	q := m.query
	if q == "" {
		for i := range m.dumps {
			m.visible = append(m.visible, i)
		}
		return
	}
	m.hits = map[int][]match{}
	caseSensitive := hasUpper(q)
	needle := q
	if !caseSensitive {
		needle = asciiLower(q)
	}
	for i, d := range m.dumps {
		src := d.lower
		if caseSensitive {
			src = d.lines
		}
		var ms []match
		for ln, s := range src {
			off := 0
			for {
				k := strings.Index(s[off:], needle)
				if k < 0 {
					break
				}
				ms = append(ms, match{ln, off + k})
				off += k + len(needle)
			}
		}
		if len(ms) > 0 {
			m.hits[i] = ms
			m.visible = append(m.visible, i)
		}
	}
}

// applySearch reruns the search and keeps the same dump selected if it
// still has matches.
func (m *model) applySearch() {
	var keep = -1
	if d := m.current(); d != nil {
		keep = m.visible[m.sel]
	}
	m.runSearch()
	idx := 0
	for i, v := range m.visible {
		if v == keep {
			idx = i
			break
		}
	}
	m.selectFile(idx)
}

// selectFile selects a list row and positions the content: at the first
// match when searching, otherwise at the bottom, where the newest output is.
func (m *model) selectFile(i int) {
	if len(m.visible) == 0 {
		m.sel, m.offset, m.cur = 0, 0, 0
		return
	}
	m.sel = clamp(i, 0, len(m.visible)-1)
	m.fixListTop()
	m.cur = 0
	if len(m.currentHits()) > 0 {
		m.scrollToMatch()
	} else {
		m.offset = m.maxOffset()
	}
}

func (m *model) fixListTop() {
	h := m.bodyHeight()
	if m.sel < m.listTop {
		m.listTop = m.sel
	}
	if m.sel >= m.listTop+h {
		m.listTop = m.sel - h + 1
	}
	m.listTop = clamp(m.listTop, 0, max(len(m.visible)-h, 0))
}

func (m model) maxOffset() int {
	d := m.current()
	if d == nil {
		return 0
	}
	return max(len(d.lines)-m.bodyHeight(), 0)
}

func (m *model) scroll(n int) { m.offset = clamp(m.offset+n, 0, m.maxOffset()) }

func (m *model) scrollToMatch() {
	ms := m.currentHits()
	if len(ms) == 0 {
		return
	}
	m.cur = clamp(m.cur, 0, len(ms)-1)
	m.offset = clamp(ms[m.cur].line-m.bodyHeight()/3, 0, m.maxOffset())
}

// nextMatch moves to the next or previous match, crossing into the
// next or previous dump at either end.
func (m *model) nextMatch(dir int) {
	if m.query == "" || len(m.visible) == 0 {
		return
	}
	if n := m.cur + dir; n >= 0 && n < len(m.currentHits()) {
		m.cur = n
		m.scrollToMatch()
		return
	}
	m.sel = (m.sel + dir + len(m.visible)) % len(m.visible)
	m.fixListTop()
	if dir > 0 {
		m.cur = 0
	} else {
		m.cur = len(m.currentHits()) - 1
	}
	m.scrollToMatch()
}

func (m *model) reload() {
	m.dumps, m.err = loadDumps(m.dir)
	m.runSearch()
	m.selectFile(m.sel)
}

// ---------- update ----------

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.input.Width = max(m.w-50, 10)
		m.fixListTop()
		m.offset = clamp(m.offset, 0, m.maxOffset())
		return m, nil

	case execDone:
		m.reload()
		return m, nil

	case tea.MouseMsg:
		if m.confirmDel {
			return m, nil
		}
		return m.handleMouse(msg), nil

	case tea.KeyMsg:
		m.msg = ""
		if m.confirmDel {
			return m.handleConfirmKey(msg)
		}
		if m.searching {
			return m.handleSearchKey(msg)
		}
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "enter":
		m.searching = false
		m.input.Blur()
		return m, nil
	case "esc":
		m.searching = false
		m.input.Blur()
		m.input.SetValue("")
		m.query = ""
		m.applySearch()
		return m, nil
	case "down", "ctrl+n":
		m.nextMatch(1)
		return m, nil
	case "up", "ctrl+p":
		m.nextMatch(-1)
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if v := m.input.Value(); v != m.query {
		m.query = v
		m.applySearch()
	}
	return m, cmd
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	half := max(m.bodyHeight()/2, 1)
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		if m.query != "" {
			m.query = ""
			m.input.SetValue("")
			m.applySearch()
			return m, nil
		}
		return m, tea.Quit

	case "up", "k":
		m.selectFile(m.sel - 1)
	case "down", "j":
		m.selectFile(m.sel + 1)
	case "left", "h":
		m.selectFile(m.sel - 1)
	case "right", "l":
		m.selectFile(m.sel + 1)

	case "shift+up", "K":
		m.scroll(-1)
	case "shift+down", "J":
		m.scroll(1)
	case "pgup", "ctrl+u", "b":
		m.scroll(-half)
	case "pgdown", "ctrl+d", " ":
		m.scroll(half)
	case "home", "g":
		m.offset = 0
	case "end", "G":
		m.offset = m.maxOffset()

	case "/":
		m.searching = true
		m.input.SetValue(m.query)
		m.input.CursorEnd()
		return m, m.input.Focus()
	case "n":
		m.nextMatch(1)
	case "N":
		m.nextMatch(-1)

	case "r", "R":
		m.reload()

	case "D":
		if m.current() != nil {
			m.confirmDel = true
		}

	case "enter", "o":
		d := m.current()
		if d == nil {
			return m, nil
		}
		line := m.offset + 1
		if ms := m.currentHits(); len(ms) > 0 {
			line = ms[m.cur].line + 1
		}
		cmd := exec.Command("less", "-N", "+"+strconv.Itoa(line)+"g", d.path)
		return m, tea.ExecProcess(cmd, func(error) tea.Msg { return execDone{} })
	}
	return m, nil
}

func (m model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "y", "Y":
		m.confirmDel = false
		m.deleteCurrent()
	case "n", "N", "q", "esc":
		m.confirmDel = false
		m.msg = "Not deleted."
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

// deleteCurrent removes the selected dump from disk and from the list,
// then selects the dump that took its place.
func (m *model) deleteCurrent() {
	d := m.current()
	if d == nil {
		return
	}
	if err := os.Remove(d.path); err != nil {
		m.msg = "Couldn't delete: " + err.Error()
		return
	}
	di := m.visible[m.sel]
	m.dumps = append(m.dumps[:di], m.dumps[di+1:]...)
	sel := m.sel
	m.runSearch()
	m.selectFile(min(sel, len(m.visible)-1))
	m.msg = "Deleted " + d.name
}

func (m model) handleMouse(msg tea.MouseMsg) model {
	inList := msg.X < m.listWidth()
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if inList {
			m.selectFile(m.sel - 1)
		} else {
			m.scroll(-3)
		}
	case tea.MouseButtonWheelDown:
		if inList {
			m.selectFile(m.sel + 1)
		} else {
			m.scroll(3)
		}
	case tea.MouseButtonLeft:
		if msg.Action == tea.MouseActionPress && inList {
			row := msg.Y - 1 // header is row 0
			if row >= 0 && row < m.bodyHeight() {
				if i := m.listTop + row; i < len(m.visible) {
					m.selectFile(i)
				}
			}
		}
	}
	return m
}

// ---------- view ----------

func (m model) View() string {
	if m.err != nil {
		return fmt.Sprintf("Can't read %s: %v\n\nPress q to quit.\n", m.dir, m.err)
	}
	lw, cw, bh := m.listWidth(), m.contentWidth(), m.bodyHeight()

	var b strings.Builder

	// header
	head := stHeader.Render("Ghostty scrollback") + stDim.Render(fmt.Sprintf("  %d dumps · %s", len(m.dumps), m.dir))
	b.WriteString(fit(head, m.w))
	b.WriteByte('\n')

	// body
	d := m.current()
	var ms []match
	if d != nil {
		ms = m.currentHits()
	}
	for r := 0; r < bh; r++ {
		b.WriteString(pad(fit(m.listRow(m.listTop+r, lw), lw), lw))
		b.WriteString(stSep.Render(" │ "))
		if d != nil {
			if ln := m.offset + r; ln < len(d.lines) {
				b.WriteString(fit(highlight(d.lines[ln], ln, ms, m.cur, len(m.query)), cw))
			}
		} else if r == 0 {
			if m.query != "" {
				b.WriteString(stDim.Render("No dumps contain that text."))
			} else {
				b.WriteString(stDim.Render("No dumps yet. Press Cmd+K in Ghostty to save one."))
			}
		}
		b.WriteByte('\n')
	}

	// status
	b.WriteString(fit(m.statusLine(), m.w))
	b.WriteByte('\n')

	// footer
	if m.confirmDel {
		q := stDel.Render("Delete "+d.name+"? [Y/n]") + stDim.Render("  enter or y to delete · n, q or esc to cancel")
		b.WriteString(fit(q, m.w))
	} else if m.searching {
		b.WriteString(fit(m.input.View()+stDim.Render("   enter done · ↑↓ next/prev match · esc clear"), m.w))
	} else {
		b.WriteString(fit(help(m.query != ""), m.w))
	}
	return b.String()
}

func (m model) listRow(i, width int) string {
	if i >= len(m.visible) {
		return ""
	}
	di := m.visible[i]
	d := m.dumps[di]
	label := d.when.Format("Mon Jan 2 15:04")
	extra := ""
	if d.tag != "" {
		extra += " " + d.tag
	}
	if m.hits != nil {
		extra += fmt.Sprintf(" %d", len(m.hits[di]))
	}
	if i == m.sel {
		return stSel.Render(pad(fit(" "+label+extra, width), width))
	}
	s := " " + label
	if d.tag != "" {
		s += " " + stTag.Render(d.tag)
	}
	if m.hits != nil {
		s += " " + stHits.Render(strconv.Itoa(len(m.hits[di])))
	}
	return s
}

func (m model) statusLine() string {
	if m.msg != "" {
		return stHits.Render(m.msg)
	}
	d := m.current()
	if d == nil {
		return ""
	}
	end := min(m.offset+m.bodyHeight(), len(d.lines))
	s := fmt.Sprintf("%s (%s) · lines %d–%d of %d",
		d.when.Format("Mon Jan 2 15:04:05"), ago(d.when), m.offset+1, end, len(d.lines))
	if ms := m.currentHits(); len(ms) > 0 {
		s += fmt.Sprintf(" · match %d/%d · %d dumps match", m.cur+1, len(ms), len(m.visible))
	}
	return stDim.Render(s)
}

func help(searching bool) string {
	k := func(key, what string) string { return stKey.Render(key) + stDim.Render(" "+what+"  ") }
	s := k("↑↓", "dump") + k("wheel/pgup/pgdn", "scroll") + k("/", "search")
	if searching {
		s += k("n/N", "next/prev match") + k("esc", "clear search")
	}
	return s + k("enter", "open in less") + k("D", "delete") + k("R", "reload") + k("q", "quit")
}

// highlight marks the matches on one line. cur is the index of the
// current match in ms.
func highlight(line string, ln int, ms []match, cur, qlen int) string {
	if len(ms) == 0 {
		return line
	}
	start := sort.Search(len(ms), func(i int) bool { return ms[i].line >= ln })
	if start == len(ms) || ms[start].line != ln {
		return line
	}
	var b strings.Builder
	pos := 0
	for i := start; i < len(ms) && ms[i].line == ln; i++ {
		c := ms[i].col
		if c < pos || c > len(line) {
			continue
		}
		e := min(c+qlen, len(line))
		b.WriteString(line[pos:c])
		st := stMatch
		if i == cur {
			st = stCurMatch
		}
		b.WriteString(st.Render(line[c:e]))
		pos = e
	}
	b.WriteString(line[pos:])
	return b.String()
}

// ---------- helpers ----------

func fit(s string, w int) string { return ansi.Truncate(s, w, "…") }

func pad(s string, w int) string {
	if n := w - ansi.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return max(lo, min(v, hi))
}
