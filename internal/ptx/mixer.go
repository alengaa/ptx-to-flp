package ptx

// Mixer reader: the tracks of a Pro Tools session with their faders, output paths and sends.
//
// Layout (see docs/FORMAT_NOTES.md): block 0x2624 holds one container per mixer track
// (0x261c audio, 0x261e aux/other, 0x261d the Master fader). Inside a track every 0x260d block
// is one routing: the first is the main output, the following ones are sends. A routing holds a
// 0x1029 block (level as a whole number in tenths of a dB at payload offset 1) and a 0x260e block
// (the destination path: an 8-byte id at +12 and the path name at +36). Send level -144 dB = off.
//
// Pro Tools does not store "which track is fed by bus X" in a place I can read, but the id of a
// bus appears inside the track that takes it as input. So the receiver of a bus is the one track
// (other than the Master fader and other than the senders) whose bytes contain the bus id.

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"strings"
)

// MixRoute is one output or send of a track.
type MixRoute struct {
	Path  string  // destination path / bus name as shown in Pro Tools
	Level float64 // dB; -Inf when off
	// Dest is the index of the receiving track in Mixer.Tracks. -1 = hardware output
	// (or an unknown one), -2 = a bus whose receiver could not be found.
	Dest int
	// Dests lists every receiver when a bus feeds several tracks (Dest is then -2).
	Dests []int
	id    []byte
}

// MixTrack is one track of the mixer.
type MixTrack struct {
	Name     string
	Playlist string // name of the playlist currently shown on the track (the name used by the audio lines)
	Kind     string // "audio", "aux" or "master"
	Color    string // colour of the track as a hex like "#13355F" (the Pro Tools palette colour, or the default of its kind)
	Fader    float64
	Out      *MixRoute // main output (nil = none)
	Sends    []MixRoute
	start, e int
}

// Mixer is the track list in session order.
type Mixer struct {
	Tracks []MixTrack
	Master int // index of the Master fader track, -1 if none
}

// Index returns the first track with this name, or -1.
func (m *Mixer) Index(name string) int {
	name = strings.TrimSpace(name)
	for i, t := range m.Tracks {
		if t.Kind != "master" && t.Playlist != "" && strings.TrimSpace(t.Playlist) == name {
			return i
		}
	}
	for i, t := range m.Tracks {
		if strings.TrimSpace(t.Name) == name {
			return i
		}
	}
	return -1
}

// trackKey returns the 8 bytes that follow the first marker 2a 00 00 00 after the name in a track entry (the key that
// ties an entry of the track list, block 0x251a, to its mixer track, block 0x261b).
func trackKey(d []byte, from, to int) string {
	if to > len(d) {
		to = len(d)
	}
	if from+8 > to {
		return ""
	}
	i := bytes.Index(d[from+8:to], []byte{0x2a, 0, 0, 0})
	if i < 0 {
		return ""
	}
	i += from + 8 + 4
	if i+8 > to {
		return ""
	}
	return string(d[i : i+8])
}

func tenthsDB(v int32) float64 {
	if v <= -1440 {
		return math.Inf(-1)
	}
	return float64(v) / 10
}

// ReadMixer reads the mixer of a .ptx.
func ReadMixer(path string) (*Mixer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d, err := decryptPTX(raw)
	if err != nil {
		return nil, err
	}
	return parseMixer(d)
}

func parseMixer(d []byte) (*Mixer, error) {
	top := findTopBlocks(d)
	conts := findByCT(top, 0x2624)
	if len(conts) == 0 {
		return nil, fmt.Errorf("this session has no mixer information")
	}
	m := &Mixer{Master: -1}
	// the track list: playlist name shown on each track, found by key
	plays := map[string]string{}
	for _, b := range findByCT(top, 0x2519) {
		for _, e := range b.kids {
			if e.ct != 0x251a || e.off+8 > len(d) {
				continue
			}
			n, _ := readPTString(d, e.off+4)
			if key := trackKey(d, e.off, e.off+e.size); key != "" && strings.TrimSpace(n) != "" {
				if _, ok := plays[key]; !ok {
					plays[key] = strings.TrimSpace(n)
				}
			}
		}
	}
	for _, k := range conts[0].kids {
		kind := ""
		switch k.ct {
		case 0x261c:
			kind = "audio"
		case 0x261e:
			kind = "aux"
		case 0x261d:
			kind = "master"
		default:
			continue
		}
		t := MixTrack{Kind: kind, start: k.off, e: k.off + k.size}
		if hb := findByCT([]*pblock{k}, 0x261b); len(hb) > 0 {
			if key := trackKey(d, hb[0].off, hb[0].off+min(hb[0].size, 200)); key != "" {
				t.Playlist = plays[key]
			}
		}
		if nb := findByCT([]*pblock{k}, 0x2619); len(nb) > 0 {
			p := nb[0].off + 2
			if p+4 <= len(d) {
				if n := rd4(d, p); n >= 0 && n < 100 && p+4+n <= len(d) {
					t.Name = strings.TrimRight(string(d[p+4:p+4+n]), "\x00")
				}
			}
		}
		if t.Name == "" {
			continue
		}
		t.Color = trackColor(d, k, kind)
		var routes []MixRoute
		var faders []float64
		for _, rb := range findByCT([]*pblock{k}, 0x260d) {
			r := MixRoute{Dest: -1}
			haveLevel := false
			for _, c := range rb.kids {
				body := d[c.off+2 : c.off+c.size]
				switch c.ct {
				case 0x1029:
					if len(body) >= 5 {
						r.Level = tenthsDB(int32(rd4(d, c.off+2+1)))
						haveLevel = true
					}
				case 0x260e:
					if len(body) >= 40 {
						n := rd4(body, 36)
						if n >= 0 && 40+n <= len(body) {
							r.Path = strings.TrimRight(string(body[40:40+n]), "\x00")
						}
						r.id = append([]byte{}, body[12:20]...)
					}
				}
			}
			if !haveLevel {
				r.Level = 0
			}
			routes = append(routes, r)
			faders = append(faders, r.Level)
		}
		if len(routes) > 0 {
			t.Fader = faders[0]
			if routes[0].Path != "" {
				r := routes[0]
				t.Out = &r
			}
			for _, r := range routes[1:] {
				if r.Path != "" {
					t.Sends = append(t.Sends, r)
				}
			}
		}
		if kind == "master" && m.Master < 0 {
			m.Master = len(m.Tracks)
		}
		m.Tracks = append(m.Tracks, t)
	}
	if len(m.Tracks) == 0 {
		return nil, fmt.Errorf("this session has no mixer tracks")
	}
	m.resolve(d)
	return m, nil
}

// resolve fills in Dest of every output and send.
func (m *Mixer) resolve(d []byte) {
	sends := func(t *MixTrack, path string) bool {
		if t.Out != nil && t.Out.Path == path {
			return true
		}
		for _, s := range t.Sends {
			if s.Path == path {
				return true
			}
		}
		return false
	}
	find := func(self int, r *MixRoute) (int, []int) {
		if m.Master >= 0 && m.Tracks[m.Master].Out != nil && m.Tracks[m.Master].Out.Path == r.Path {
			return m.Master, nil // everything sent to the master's path goes through the Master fader
		}
		var cand []int
		for i := range m.Tracks {
			t := &m.Tracks[i]
			if i == self || i == m.Master || sends(t, r.Path) {
				continue
			}
			if len(r.id) == 8 && bytes.Contains(d[t.start:t.e], r.id) {
				cand = append(cand, i)
			}
		}
		if len(cand) == 1 {
			return cand[0], nil
		}
		// several tracks mention the id: fall back to a track named like the bus
		var named []int
		for i := range m.Tracks {
			if i == self || i == m.Master {
				continue
			}
			n := strings.ToUpper(strings.TrimSpace(m.Tracks[i].Name))
			p := strings.ToUpper(strings.TrimSpace(r.Path))
			if n == p || strings.HasSuffix(n, " "+p) || strings.HasSuffix(n, "-"+p) {
				named = append(named, i)
			}
		}
		if len(named) == 1 {
			return named[0], nil
		}
		if len(cand) == 0 && len(named) == 0 {
			return -1, nil // an output of the interface
		}
		if len(cand) > 1 {
			return -2, cand // the bus feeds several tracks
		}
		return -2, nil
	}
	for i := range m.Tracks {
		t := &m.Tracks[i]
		if t.Out != nil {
			t.Out.Dest, t.Out.Dests = find(i, t.Out)
		}
		for j := range t.Sends {
			t.Sends[j].Dest, t.Sends[j].Dests = find(i, &t.Sends[j])
		}
	}
}

// trackColor reads the colour of a mixer track container as a hex. Pro Tools stores a palette
// position (24*row + column); the value 0xFFFE (or nothing at all) means the default colour of
// that kind of track.
func trackColor(d []byte, k *pblock, kind string) string {
	v := -1
	if kind == "audio" {
		if bs := findByCT([]*pblock{k}, 0x2104); len(bs) > 0 {
			end := bs[0].off + bs[0].size
			if end+3 <= len(d) && d[end] == 0x01 {
				v = int(d[end+1]) | int(d[end+2])<<8
			}
		}
	} else {
		x := d[k.off : k.off+k.size]
		if p := bytes.Index(x, []byte{0xe0, 0x3f, 0x00, 0x01}); p >= 0 && p+6 <= len(x) {
			v = int(x[p+4]) | int(x[p+5])<<8
		}
	}
	if h := paletteHex(v); h != "" {
		return h
	}
	return DefaultColor(kind)
}
