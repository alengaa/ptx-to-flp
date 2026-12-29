package flp

// Mixer part of the FLP: inserts with names, routing, send levels and volumes.
// Layout verified with small hand-made FL Studio 26.1.6 projects (docs/FORMAT_NOTES.md).

import (
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"strconv"
)

// MaxInserts is how many inserts FL Studio has besides the master and the "current" one.
const MaxInserts = 125

// InsertRoute sends an insert to another one. Dest 0 is the FL Studio master.
type InsertRoute struct {
	Dest  int
	Level float64 // dB
}

// Insert is one mixer insert (number 1, 2, ... in order).
type Insert struct {
	Name   string
	Color  string  // "#RRGGBB"; empty = FL Studio's default
	Linked bool    // a playlist track feeds it (FL sets bit 0x2000 in the block flags)
	Fader  float64 // dB
	Routes []InsertRoute
}

// parseHex reads "#RRGGBB".
func parseHex(h string) (r, g, b byte, ok bool) {
	if len(h) != 7 || h[0] != '#' {
		return 0, 0, 0, false
	}
	var v [3]byte
	for i := 0; i < 3; i++ {
		x, err := strconv.ParseUint(h[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return 0, 0, 0, false
		}
		v[i] = byte(x)
	}
	return v[0], v[1], v[2], true
}

// ---- level scale -----------------------------------------------------------------------------

// FL stores a level as a whole number where 12800 = 0 dB and 16000 = +5.6 dB (its maximum).
// The curve is not a simple formula, so it is interpolated (monotone cubic, in the log domain)
// through points read from FL Studio itself.
var levelDB = []float64{-60, -50, -40, -30, -25, -20, -13.5, -10, -6, -4.3, -3, -2, -1, 0, 3, 5.6}
var levelVal = []float64{53, 166, 509, 1467, 2382, 3700, 6063, 7612, 9575, 10460, 11153, 11695, 12244, 12800, 14500, 16000}

// FLLevel converts dB to FL's level value. -Inf (or below about -100 dB) gives 0.
func FLLevel(db float64) uint32 {
	n := len(levelDB)
	switch {
	case math.IsNaN(db) || db <= -100:
		return 0
	case db >= levelDB[n-1]:
		return uint32(levelVal[n-1])
	case db < levelDB[0]:
		// below the table the level follows the amplitude
		return uint32(math.Round(levelVal[0] * math.Pow(10, (db-levelDB[0])/20)))
	}
	x := levelDB
	y := make([]float64, n)
	for i, v := range levelVal {
		y[i] = math.Log(v)
	}
	// Fritsch-Carlson slopes
	h := make([]float64, n-1)
	s := make([]float64, n-1)
	for i := range h {
		h[i] = x[i+1] - x[i]
		s[i] = (y[i+1] - y[i]) / h[i]
	}
	m := make([]float64, n)
	m[0], m[n-1] = s[0], s[n-2]
	for i := 1; i < n-1; i++ {
		if s[i-1]*s[i] <= 0 {
			continue
		}
		w1, w2 := 2*h[i]+h[i-1], h[i]+2*h[i-1]
		m[i] = (w1 + w2) / (w1/s[i-1] + w2/s[i])
	}
	i := sort.Search(n-1, func(i int) bool { return x[i+1] > db })
	t := (db - x[i]) / h[i]
	t2, t3 := t*t, t*t*t
	ln := (2*t3-3*t2+1)*y[i] + (t3-2*t2+t)*h[i]*m[i] + (-2*t3+3*t2)*y[i+1] + (t3-t2)*h[i]*m[i+1]
	return uint32(math.Round(math.Exp(ln)))
}

// ---- events ---------------------------------------------------------------------------------

type mixRow [12]byte

func newRow(key uint16, param, kind byte, val uint32) mixRow {
	var r mixRow
	r[4], r[5] = param, kind
	binary.LittleEndian.PutUint16(r[6:], key)
	binary.LittleEndian.PutUint32(r[8:], val)
	return r
}

// applyMixer replaces the template's insert section with one for the given inserts.
// evs must contain the template's insert blocks (event 236 ... event 225).
//
// master carries the name and colour of the FL Studio master (an empty Name/Color leaves them as they are).
// No empty inserts are added: the list is the master, the given inserts and the "current" block.
func applyMixer(evs []flEv, master Insert, ins []Insert) ([]flEv, error) {
	if len(ins) > MaxInserts {
		return nil, errors.New("too many inserts")
	}
	f := indexOfID(evs, 236, 0)
	t := indexOfID(evs, 225, f)
	if f < 1 || t < 0 {
		return nil, errors.New("internal template is damaged")
	}
	// template pieces: the events of its first (master), second (normal) and last (current) block
	var starts []int
	for i := f; i < t; i++ {
		if evs[i].id == 236 {
			starts = append(starts, i)
		}
	}
	if len(starts) < 3 {
		return nil, errors.New("internal template is damaged")
	}
	blockEnd := func(k int) int { // block k runs to its event 147
		for i := starts[k]; i < t; i++ {
			if evs[i].id == 147 {
				return i + 1
			}
		}
		return t
	}
	masterBlk := append([]flEv{}, evs[starts[0]:blockEnd(0)]...)
	normal := append([]flEv{}, evs[starts[1]:blockEnd(1)]...)
	current := append([]flEv{}, evs[starts[len(starts)-1]:blockEnd(len(starts)-1)]...)
	// template mixer parameters: the global row and the 32 rows of the first insert
	tab := evs[t].data
	if len(tab) < 12*33 {
		return nil, errors.New("internal template is damaged")
	}
	var global mixRow
	copy(global[:], tab[:12])
	var group []mixRow
	for k := 1; k <= 32; k++ {
		var r mixRow
		copy(r[:], tab[12*k:])
		group = append(group, r)
	}

	withRoute := func(block []flEv, flags []byte) []flEv {
		out := make([]flEv, len(block))
		for i, e := range block {
			out[i] = flEv{e.id, append([]byte{}, e.data...)}
			if e.id == 235 {
				out[i].data = flags
			}
		}
		return out
	}

	var out []flEv
	// FL Studio writes event 42 as 1 for an insert that has a colour (0 otherwise); a colour with
	// a 0 there made FL show no colour and crash.
	colorEv := func(h string) byte {
		if r, g, b, ok := parseHex(h); ok {
			out = append(out, flEv{149, []byte{r, g, b, 0}})
			return 1
		}
		return 0
	}
	setLinked := func(block []flEv, linked bool) []flEv {
		if !linked {
			return block
		}
		for i, e := range block {
			if e.id == 236 && len(e.data) >= 8 {
				d := append([]byte{}, e.data...)
				d[5] |= 0x20 // 0x2000
				block[i].data = d
			}
		}
		return block
	}
	// the master: [colour 149] [42] [name 204] [block]
	out = append(out, evs[:f-1]...)
	// event 103 (just before the master block) is the number of mixer blocks: the master, the
	// inserts and the "current" one. FL Studio reads that many blocks, so it must match.
	for k := len(out) - 1; k >= 0 && k >= len(out)-4; k-- {
		if out[k].id == 103 && len(out[k].data) == 2 {
			out[k] = flEv{103, []byte{byte(len(ins) + 2), byte((len(ins) + 2) >> 8)}}
			break
		}
	}
	mf := colorEv(master.Color)
	out = append(out, flEv{42, []byte{mf}})
	if master.Name != "" {
		out = append(out, flEv{204, utf16z(master.Name)})
	}
	out = append(out, withRoute(masterBlk, []byte{0})...)
	add := func(block []flEv, name, color string) {
		c := colorEv(color)
		out = append(out, flEv{42, []byte{c}})
		if name != "" {
			out = append(out, flEv{204, utf16z(name)})
		}
		out = append(out, block...)
	}
	for _, in := range ins {
		maxDest := 0
		for _, r := range in.Routes {
			if r.Dest > maxDest {
				maxDest = r.Dest
			}
		}
		flags := make([]byte, maxDest+1)
		for _, r := range in.Routes {
			flags[r.Dest] = 1
		}
		add(setLinked(withRoute(normal, flags), in.Linked), in.Name, in.Color)
	}
	add(withRoute(current, []byte{0}), "", "")
	var rows []mixRow
	rows = append(rows, global)
	groupFor := func(k int, base uint16, vol uint32) []mixRow {
		g := make([]mixRow, len(group))
		for i, r := range group {
			g[i] = r
			key := binary.LittleEndian.Uint16(r[6:])&0x3f | base
			binary.LittleEndian.PutUint16(g[i][6:], key)
			if r[4] == 0xc0 && vol != 0xffffffff {
				binary.LittleEndian.PutUint32(g[i][8:], vol)
			}
		}
		return g
	}
	rows = append(rows, groupFor(0, 0x7000, 0xffffffff)...)
	for k, in := range ins {
		src := uint16(0x7000 + 0x40*(k+1))
		rows = append(rows, groupFor(k+1, src, FLLevel(in.Fader))...)
		rs := append([]InsertRoute{}, in.Routes...)
		sort.SliceStable(rs, func(a, b int) bool { return rs[a].Dest < rs[b].Dest })
		for _, r := range rs {
			if v := FLLevel(r.Level); v != 12800 {
				rows = append(rows, newRow(src, byte(r.Dest), 0x20, v))
			}
		}
	}
	rows = append(rows, groupFor(0, 0xed40, 0xffffffff)...)
	data := make([]byte, 0, 12*len(rows))
	for _, r := range rows {
		data = append(data, r[:]...)
	}
	out = append(out, flEv{225, data})
	out = append(out, evs[t+1:]...)
	return out, nil
}

// applyPlaylistTracks sets how the playlist tracks look in FL Studio: for every playlist line
// that feeds an insert, the track gets the insert's colour and name and is linked to the insert;
// the second line of a pair on the same insert is grouped with the line above it.
// Layout of event 238 (70 bytes): u32 track number (from 1), RGB at 4..6, byte 46 = grouped with
// the track above, byte 49 = linked to an insert whose number (u32) is at 53..56 (ffffffff = none).
// Event 43 (1 byte) that follows says whether the track has a name (1), and event 239 holds it.
func applyPlaylistTracks(evs []flEv, lines []lineLook) []flEv {
	out := make([]flEv, 0, len(evs)+len(lines))
	n := 0
	for i := 0; i < len(evs); i++ {
		e := evs[i]
		out = append(out, e)
		if e.id != 238 || len(e.data) < 57 {
			continue
		}
		n++
		li := n - 1
		var lk lineLook
		if li < len(lines) {
			lk = lines[li]
		}
		if lk.insert == 0 {
			continue
		}
		d := append([]byte{}, e.data...)
		if r, g, b, ok := parseHex(lk.color); ok {
			d[4], d[5], d[6] = r, g, b
		}
		if lk.grouped {
			d[46] = 1
			d[49] = 0
			binary.LittleEndian.PutUint32(d[53:], 0xffffffff)
		} else {
			d[49] = 1
			binary.LittleEndian.PutUint32(d[53:], uint32(lk.insert))
		}
		out[len(out)-1].data = d
		// the name event(s) that follow
		if i+1 < len(evs) && evs[i+1].id == 43 {
			i++
			out = append(out, flEv{43, []byte{1}})
			if i+1 < len(evs) && evs[i+1].id == 239 {
				i++ // replace an existing name
			}
			out = append(out, flEv{239, utf16z(lk.name)})
		}
	}
	return out
}
