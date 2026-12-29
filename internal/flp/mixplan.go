package flp

import (
	"fmt"
	"sort"
	"strings"

	"github.com/alengaa/ptx-to-flp/internal/ptx"
)

// mixPlan says which insert every playlist line feeds and how the inserts are wired.
type mixPlan struct {
	lineInsert []int // insert number per line, 0 = FL Studio master
	lines      []lineLook
	master     Insert // name and colour of the FL Studio master
	inserts    []Insert
	notes      []string // things the user should look at (printed as "NOTE:" lines)
	info       []string
}

// lineLook is how a playlist track is shown in FL Studio: name, colour, the insert it feeds, and
// whether it is grouped with the track above (the second line of an L/R pair on the same insert).
type lineLook struct {
	name    string
	color   string
	insert  int
	grouped bool
}

// planMixer decides which Pro Tools tracks become inserts. A track gets an insert when one of its
// playlist lines has at least one audio clip placed (muted clips count; recovered takes and
// playlists on no track do not), plus every track those tracks send to, directly or through other
// tracks (buses, effects returns). The Master fader is the FL Studio master itself (it only gives
// it its name and colour). Everything that goes to an output of the interface other than the
// Master fader's path is sent to the FL Studio master.
func planMixer(m *ptx.Mixer, lines []ptx.AudioLine, nRegular int) mixPlan {
	p := mixPlan{lineInsert: make([]int, len(lines))}
	lineTrack := make([]int, len(lines))
	used := map[int]bool{}
	dupNote := map[string]bool{}
	for li, ln := range lines {
		lineTrack[li] = -1
		audible := false
		if li < nRegular && !ln.Inactive {
			for _, c := range ln.Clips {
				if c.File != "" {
					audible = true
					break
				}
			}
		}
		if !audible {
			continue
		}
		ti := m.Index(ln.Name)
		if ti < 0 {
			p.notes = append(p.notes, fmt.Sprintf("Playlist %q has no track with that name in the mixer; its clips go to the master.", strings.TrimSpace(ln.Name)))
			continue
		}
		n := 0
		for _, t := range m.Tracks {
			if strings.TrimSpace(t.Name) == strings.TrimSpace(ln.Name) {
				n++
			}
		}
		if n > 1 && !dupNote[ln.Name] {
			dupNote[ln.Name] = true
			p.notes = append(p.notes, fmt.Sprintf("%d tracks are named %q; the clips were attached to the first one.", n, strings.TrimSpace(ln.Name)))
		}
		lineTrack[li] = ti
		used[ti] = true
	}
	if len(used) == 0 {
		return p
	}
	// every track fed by the used ones
	recvOf := func(r ptx.MixRoute) []int {
		if r.Dest >= 0 {
			return []int{r.Dest}
		}
		if r.Dest == -2 {
			return r.Dests
		}
		return nil
	}
	var visit func(i int)
	visit = func(i int) {
		t := m.Tracks[i]
		next := []int{}
		if t.Out != nil {
			next = append(next, recvOf(*t.Out)...)
		}
		for _, s := range t.Sends {
			if s.Level > -100 {
				next = append(next, recvOf(s)...)
			}
		}
		for _, j := range next {
			if j != m.Master && !used[j] {
				used[j] = true
				visit(j)
			}
		}
	}
	for i := range m.Tracks {
		if used[i] {
			visit(i)
		}
	}
	// order: the tracks that hold the clips first, in playlist order (so insert 1, 2, ... follow the
	// playlist lines), then buses and effects in session order, the Master fader last
	var order []int
	placed := map[int]bool{}
	for _, ti := range lineTrack {
		if ti >= 0 && !placed[ti] {
			placed[ti] = true
			order = append(order, ti)
		}
	}
	for i := range m.Tracks {
		if used[i] && i != m.Master && !placed[i] {
			order = append(order, i)
		}
	}
	if len(order) > MaxInserts {
		p.notes = append(p.notes, fmt.Sprintf("The mixer would need %d inserts but FL Studio has %d, so the tracks were not translated.", len(order), MaxInserts))
		return p
	}
	insertOf := map[int]int{}
	names := map[string]int{}
	for k, ti := range order {
		insertOf[ti] = k + 1
	}
	if m.Master >= 0 {
		insertOf[m.Master] = 0
		mt := m.Tracks[m.Master]
		p.master = Insert{Name: strings.TrimSpace(mt.Name), Color: mt.Color}
	}
	// destinations of a route, as insert numbers
	destsOf := func(r ptx.MixRoute) []int {
		var out []int
		for _, j := range recvOf(r) {
			if n, ok := insertOf[j]; ok {
				out = append(out, n)
			}
		}
		return out
	}
	for _, ti := range order {
		t := m.Tracks[ti]
		name := strings.TrimSpace(t.Name)
		if pl := strings.TrimSpace(t.Playlist); pl != "" && t.Kind != "master" {
			name = pl // the name shown in the Pro Tools track list
		}
		names[name]++
		if names[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, names[name])
		}
		in := Insert{Name: name, Color: t.Color, Fader: t.Fader}
		if t.Fader > 5.6 {
			p.notes = append(p.notes, fmt.Sprintf("Track %q has its fader at %+.1f dB; FL Studio's insert volume stops at +5.6 dB.", t.Name, t.Fader))
		}
		have := map[int]bool{}
		addRoute := func(dest int, lvl float64) {
			if have[dest] {
				return
			}
			have[dest] = true
			in.Routes = append(in.Routes, InsertRoute{Dest: dest, Level: lvl})
		}
		switch {
		case t.Out == nil:
			p.notes = append(p.notes, fmt.Sprintf("Track %q has no output; it is sent to the master.", t.Name))
			addRoute(0, 0)
		case t.Out.Dest >= 0 || (t.Out.Dest == -2 && len(t.Out.Dests) > 0):
			for _, n := range destsOf(*t.Out) {
				addRoute(n, 0)
			}
		case t.Out.Dest == -2:
			p.notes = append(p.notes, fmt.Sprintf("Track %q goes to %q but I could not find which track receives it; it is sent to the master.", t.Name, t.Out.Path))
			addRoute(0, 0)
		default:
			var where string
			if m.Master >= 0 && m.Tracks[m.Master].Out != nil {
				where = fmt.Sprintf("%q, which is not the path of %q (%q)", t.Out.Path, m.Tracks[m.Master].Name, m.Tracks[m.Master].Out.Path)
			} else {
				where = fmt.Sprintf("%q", t.Out.Path)
			}
			p.notes = append(p.notes, fmt.Sprintf("Track %q goes straight to %s; it skips the Master fader. It is sent to the FL Studio master.", t.Name, where))
			addRoute(0, 0)
		}
		{
			for _, s := range t.Sends {
				if s.Level <= -100 {
					continue // off
				}
				switch {
				case s.Dest >= 0 || (s.Dest == -2 && len(s.Dests) > 0):
					for _, n := range destsOf(s) {
						if !have[n] {
							addRoute(n, s.Level) // every receiver gets this send's own level
						}
					}
				default:
					p.notes = append(p.notes, fmt.Sprintf("Track %q has a send to %q at %+.1f dB that no track receives; the send was skipped.", t.Name, s.Path, s.Level))
				}
			}
		}
		sort.SliceStable(in.Routes, func(a, b int) bool { return in.Routes[a].Dest < in.Routes[b].Dest })
		p.inserts = append(p.inserts, in)
	}
	p.lines = make([]lineLook, len(lines))
	for li, ti := range lineTrack {
		if ti >= 0 {
			n := insertOf[ti]
			p.lineInsert[li] = n
			p.inserts[n-1].Linked = true
			p.lines[li] = lineLook{name: p.inserts[n-1].Name, color: m.Tracks[ti].Color, insert: n,
				grouped: li > 0 && p.lineInsert[li-1] == n}
		}
	}
	nLines := 0
	for _, v := range p.lineInsert {
		if v > 0 {
			nLines++
		}
	}
	p.info = append(p.info, fmt.Sprintf("Mixer: %d inserts (%d playlist lines feed them), routing and send levels copied.", len(p.inserts), nLines))
	return p
}
