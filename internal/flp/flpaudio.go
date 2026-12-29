package flp

// Builds an FLP that contains the tempo (+ automation) and audio clips placed on
// playlist lines. Audio-clip structures are copied from a project saved by FL Studio
// 26.1.6 (audio_base.flp); only the clip positions, sources, names and pan are patched.

import (
	"github.com/alengaa/ptx-to-flp/internal/ptx"

	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

//go:embed assets/audio_base.flp
var flpAudioBase []byte

type flEv struct {
	id   byte
	data []byte
}

// parseFLEvents splits an FLP into its 22-byte header and its events.
// Event 172 carries a 3-byte value in FL 26 (verified by the stream ending exactly at EOF).
func parseFLEvents(b []byte) ([]byte, []flEv, error) {
	if len(b) < 22 || string(b[:4]) != "FLhd" || string(b[14:18]) != "FLdt" {
		return nil, nil, errors.New("not an FLP")
	}
	var evs []flEv
	pos := 22
	for pos < len(b) {
		id := b[pos]
		pos++
		var n int
		switch {
		case id < 64:
			n = 1
		case id < 128:
			n = 2
		case id < 192:
			n = 4
		default:
			shift := 0
			for {
				if pos >= len(b) {
					return nil, nil, errors.New("truncated FLP")
				}
				c := int(b[pos])
				pos++
				n |= (c & 0x7f) << shift
				shift += 7
				if c&0x80 == 0 {
					break
				}
			}
		}
		if id == 172 {
			n = 3
		}
		if pos+n > len(b) {
			return nil, nil, errors.New("truncated FLP")
		}
		evs = append(evs, flEv{id, b[pos : pos+n]})
		pos += n
	}
	return b[:22], evs, nil
}

func serializeFL(head []byte, evs []flEv) []byte {
	out := append([]byte{}, head...)
	for _, e := range evs {
		out = append(out, e.id)
		if e.id >= 192 {
			out = append(out, varLen(len(e.data))...)
		}
		out = append(out, e.data...)
	}
	binary.LittleEndian.PutUint32(out[18:], uint32(len(out)-22))
	return out
}

func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2+2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return append(b, 0, 0)
}

func indexOfID(evs []flEv, id byte, from int) int {
	for i := from; i < len(evs); i++ {
		if evs[i].id == id {
			return i
		}
	}
	return -1
}

// ---- tempo map: seconds <-> beats ------------------------------------------------

type tempoMap struct {
	beat, bpm, time []float64 // segment start (beats), tempo, cumulative seconds at start
}

func newTempoMap(ev []ptx.TempoEvent) tempoMap {
	var m tempoMap
	add := func(b, bpm float64) {
		t := 0.0
		if n := len(m.beat); n > 0 {
			t = m.time[n-1] + (b-m.beat[n-1])*60/m.bpm[n-1]
		}
		m.beat = append(m.beat, b)
		m.bpm = append(m.bpm, bpm)
		m.time = append(m.time, t)
	}
	if len(ev) == 0 || ev[0].Ticks != 0 {
		bpm := 120.0
		if len(ev) > 0 {
			bpm = ev[0].BPM
		}
		add(0, bpm)
	}
	for _, e := range ev {
		if n := len(m.beat); n > 0 && e.Beats() <= m.beat[n-1] {
			m.bpm[n-1] = e.BPM // same position: later event wins
			continue
		}
		add(e.Beats(), e.BPM)
	}
	return m
}

func (m tempoMap) timeAtBeat(b float64) float64 {
	i := sort.Search(len(m.beat), func(i int) bool { return m.beat[i] > b }) - 1
	if i < 0 {
		i = 0
	}
	return m.time[i] + (b-m.beat[i])*60/m.bpm[i]
}

func (m tempoMap) beatAtTime(t float64) float64 {
	i := sort.Search(len(m.time), func(i int) bool { return m.time[i] > t }) - 1
	if i < 0 {
		i = 0
	}
	return m.beat[i] + (t-m.time[i])*m.bpm[i]/60
}

// ---- pan ------------------------------------------------------------------------

const (
	panLeft   = 0
	panCenter = 6400
	panRight  = 12800
)

var sideRe = regexp.MustCompile(`(?i)(?:^|[\s._\-(\[])([lr])[)\]]?$`)

// lineSides decides hard-pan sides for the selected lines: two consecutive lines with
// the same track label that really are a split-stereo pair (first = left); otherwise a trailing
// L / R in the name decides; anything else stays centered.
// clipSide returns "l" or "r" when the first clip's file is named like a split-stereo half
// (for example "take.L.wav" / "take.R.wav"), else "".
func clipSide(l ptx.AudioLine) string {
	if len(l.Clips) == 0 {
		return ""
	}
	// Fade pieces (backing bits of the instrumental on a take line) say nothing about the line.
	first := l.Clips[0]
	for _, c := range l.Clips {
		if !c.Fade {
			first = c
			break
		}
	}
	f := strings.TrimSpace(first.File)
	f = strings.TrimSuffix(f, filepath.Ext(f))
	if m := sideRe.FindStringSubmatch(f); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// isStereoPair is true for two consecutive lines that share a track label and are the two
// halves of one stereo track: their files end in .L / .R, or they hold the same clips at the
// same positions. Two mono takes lines that merely share a name are not a pair.
func isStereoPair(a, b ptx.AudioLine) bool {
	if a.Name != b.Name {
		return false
	}
	if clipSide(a) == "l" && clipSide(b) == "r" {
		return true
	}
	if len(a.Clips) == 0 || len(a.Clips) != len(b.Clips) {
		return false
	}
	for i := range a.Clips {
		if a.Clips[i].Start != b.Clips[i].Start || a.Clips[i].Length != b.Clips[i].Length {
			return false
		}
	}
	return true
}

func lineSides(lines []ptx.AudioLine) []int {
	sides := make([]int, len(lines))
	for i := range sides {
		sides[i] = panCenter
	}
	for i := 0; i < len(lines); i++ {
		if i+1 < len(lines) && isStereoPair(lines[i], lines[i+1]) {
			sides[i], sides[i+1] = panLeft, panRight
			i++
			continue
		}
		// A lone line is panned only when its audio files say it is one half of a stereo
		// recording (".L" / ".R"); a track name such as "Low L" proves nothing.
		switch clipSide(lines[i]) {
		case "l":
			sides[i] = panLeft
		case "r":
			sides[i] = panRight
		}
	}
	return sides
}

// ---- builder -------------------------------------------------------------------

// BuildOptions controls BuildFLPFull.
type BuildOptions struct {
	Events   []ptx.TempoEvent // tempo events as read from the PTX (not shifted)
	StartBar int              // song starts at this bar (1 = session start)
	Audio    *ptx.PTXAudio    // nil = no audio
	Lines    int              // lines with content to use: >0 first N, 0 = all, <0 none
	AudioDir string           // folder holding the session's audio files
	// PathFor, if set, can replace the sample path written for the clip on line index li.
	PathFor func(li int, found string) string
	// RecoverTakes also places the session's unplaced regions (see ptx.PTXAudio.Unplaced) on
	// extra lines below the regular audio, at their stored positions. Best guess only.
	RecoverTakes bool
	// AddDiskTakes also places audio files found on disk that the session does not register
	// (ptx.PTXAudio.DiskTakes), at their recording timestamp.
	AddDiskTakes bool
	// Mixer, if set, also translates the tracks: one FL Studio insert per track that has audible
	// clips (plus the buses they feed), with routing, send levels and volumes.
	Mixer *ptx.Mixer
}

// flItemMuted is the playlist item flag FL Studio sets on a muted clip (seen as 0x2040).
const flItemMuted = 0x2000

type plItem struct {
	tick       uint32
	ch         int
	lenTicks   uint32
	lane       int
	startMS    float32
	endMS      float32
	isAutoClip bool
	muted      bool
	fadeInMS   float32
	fadeOutMS  float32
}

// BuildFLPFull creates the project and returns it with a human-readable report.
func BuildFLPFull(o BuildOptions) ([]byte, string, error) {
	if len(o.Events) == 0 {
		return nil, "", errors.New("no tempo information")
	}
	if o.StartBar < 1 {
		o.StartBar = 1
	}
	shifted := ShiftToStart(o.Events, o.StartBar)
	distinct := false
	for _, e := range shifted {
		if e.BPM != shifted[0].BPM {
			distinct = true
		}
	}
	bpm, _ := ClampFLTempo(shifted[0].BPM)

	if o.Audio == nil {
		if distinct {
			b, _, err := BuildFLPWithAutomation(shifted)
			return b, "", err
		}
		return BuildFLP(bpm), "", nil
	}

	// choose the base project
	var base []byte
	if distinct {
		b, _, err := BuildFLPWithAutomation(shifted)
		if err != nil {
			return nil, "", err
		}
		base = b
	} else {
		base = append([]byte{}, flpAudioBase...)
	}
	head, evs, err := parseFLEvents(base)
	if err != nil {
		return nil, "", err
	}
	_, aevs, err := parseFLEvents(flpAudioBase)
	if err != nil {
		return nil, "", err
	}

	// the reference's first audio channel record (events 64 .. before the next 64)
	c0 := indexOfID(aevs, 64, 0)
	c1 := indexOfID(aevs, 64, c0+1)
	c2 := indexOfID(aevs, 64, c1+1)
	if c0 < 0 || c1 < 0 || c2 < 0 {
		return nil, "", errors.New("internal template is damaged")
	}
	chanTpl := aevs[c1:c2]
	// the reference's first playlist item (an untouched audio clip)
	pl := aevs[indexOfID(aevs, 233, 0)].data
	if len(pl) < 88 {
		return nil, "", errors.New("internal template is damaged")
	}
	audioItem := append([]byte{}, pl[:88]...)

	// where do channel records go, and what do we drop?
	first64 := indexOfID(evs, 64, 0)
	end99 := indexOfID(evs, 99, first64)
	if first64 < 0 || end99 < 0 {
		return nil, "", errors.New("internal template is damaged")
	}
	insertAt := end99
	if !distinct { // audio-only base: keep its Sampler channel, drop its 2 sample channels
		second64 := indexOfID(evs, 64, first64+1)
		if second64 < 0 {
			return nil, "", errors.New("internal template is damaged")
		}
		evs = append(evs[:second64:second64], evs[end99:]...)
		insertAt = second64
	}

	// select lines
	lines := o.Audio.Lines
	if o.Lines < 0 { // takes only
		lines = nil
	} else if o.Lines > 0 && o.Lines < len(lines) {
		lines = lines[:o.Lines]
	}
	lines = append([]ptx.AudioLine{}, lines...)
	nRegular := len(lines)
	var extra []ptx.AudioClip
	if o.RecoverTakes {
		extra = append(extra, o.Audio.Unplaced...)
	}
	if o.AddDiskTakes {
		extra = append(extra, o.Audio.DiskTakes...)
	}
	if len(extra) > 0 {
		sort.SliceStable(extra, func(a, b int) bool { return extra[a].Start < extra[b].Start })
		for i, lane := range ptx.PackLanes(extra) {
			lines = append(lines, ptx.AudioLine{Name: fmt.Sprintf("Recovered takes %d", i+1), Clips: lane})
		}
	}
	sides := lineSides(lines)
	var plan mixPlan
	if o.Mixer != nil {
		plan = planMixer(o.Mixer, lines, nRegular)
	}
	sr := float64(o.Audio.SampleRate)
	origMap := newTempoMap(o.Events)
	t0 := origMap.timeAtBeat(float64(o.StartBar-1) * 4)
	newMap := newTempoMap(shifted)

	var report strings.Builder
	type chanKey struct {
		path   string
		pan    int
		insert int
	}
	chanID := map[chanKey]int{}
	var chanOrder []chanKey
	var items []plItem
	skippedEarly, noFile, missing := 0, 0, 0
	firstClipSec := math.Inf(1)

	for li, line := range lines {
		lane := li + 1
		for _, c := range line.Clips {
			if c.File == "" {
				noFile++
				continue
			}
			path := ptx.FindAudioFile(o.AudioDir, c.File)
			if path == "" {
				missing++
				path = filepath.Join(o.AudioDir, strings.TrimSpace(filepath.Base(strings.ReplaceAll(c.File, "\\", "/"))))
			}
			if o.PathFor != nil {
				path = o.PathFor(li, path)
			}
			key := chanKey{path, sides[li], insertFor(plan, li)}
			id, ok := chanID[key]
			if !ok {
				id = len(chanOrder) + 1
				chanID[key] = id
				chanOrder = append(chanOrder, key)
			}
			tStart := float64(c.Start)/sr - t0
			tEnd := float64(c.Start+c.Length)/sr - t0
			if tEnd <= 0 {
				skippedEarly++
				continue
			}
			src := float64(c.SrcOffset)
			if tStart < 0 { // starts before the song: trim the start
				src += -tStart * sr
				tStart = 0
			}
			// Starts and ends use the same rounding (nearest tick), so clips that touch in Pro
			// Tools land on the very same tick and touch in FL too. The sub-tick difference is
			// absorbed in the source offset, so the audio itself stays on its exact time.
			tickF := newMap.beatAtTime(tStart) * flPPQ
			tick := math.Round(tickF)
			tc := newMap.timeAtBeat(tick / flPPQ)
			if src+(tc-tStart)*sr < 0 { // no source before the start of the file: place it late instead
				tick = math.Ceil(tickF - 1e-6)
				tc = newMap.timeAtBeat(tick / flPPQ)
			}
			src += (tc - tStart) * sr
			endTick := math.Round(newMap.beatAtTime(tEnd) * flPPQ)
			if endTick <= tick {
				endTick = tick + 1
			}
			firstClipSec = math.Min(firstClipSec, tStart)
			items = append(items, plItem{
				tick: uint32(tick), ch: id, lenTicks: uint32(endTick - tick), lane: lane,
				startMS:   float32(src / sr * 1000),
				endMS:     float32(float64(c.SrcOffset+c.Length) / sr * 1000),
				muted:     li >= nRegular || line.Inactive || c.Muted, // recovered takes, playlists on no track and clips muted in Pro Tools
				fadeInMS:  float32(float64(c.FadeIn) / sr * 1000),
				fadeOutMS: float32(float64(c.FadeOut) / sr * 1000),
			})
		}
		fmt.Fprintf(&report, "  line %d: %s (%d clips)\n", lane, line.Name, len(line.Clips))
	}

	// channel records
	var chEvs []flEv
	for k, key := range chanOrder {
		stem := strings.TrimSuffix(filepath.Base(key.path), filepath.Ext(key.path))
		for _, e := range chanTpl {
			d := append([]byte{}, e.data...)
			switch e.id {
			case 64:
				binary.LittleEndian.PutUint16(d, uint16(k+1))
			case 212:
				binary.LittleEndian.PutUint32(d[40:], uint32(12+26*k))
				binary.LittleEndian.PutUint32(d[44:], uint32(96+26*k))
			case 203:
				d = utf16z(stem)
			case 196:
				d = utf16z(key.path)
			case 219:
				binary.LittleEndian.PutUint32(d, uint32(key.pan))
			case 104: // the insert this channel plays through
				binary.LittleEndian.PutUint16(d, uint16(key.insert))
			}
			chEvs = append(chEvs, flEv{e.id, d})
		}
	}
	evs = append(evs[:insertAt:insertAt], append(chEvs, evs[insertAt:]...)...)

	// automation clip goes on the line below the audio
	autoLane := len(lines) + 1
	var plData []byte
	sort.SliceStable(items, func(a, b int) bool {
		if items[a].tick != items[b].tick {
			return items[a].tick < items[b].tick
		}
		return items[a].lane < items[b].lane
	})
	for _, it := range items {
		b := append([]byte{}, audioItem...)
		binary.LittleEndian.PutUint32(b[0:], it.tick)
		binary.LittleEndian.PutUint16(b[6:], uint16(it.ch))
		binary.LittleEndian.PutUint32(b[8:], it.lenTicks)
		binary.LittleEndian.PutUint16(b[12:], uint16(500-it.lane))
		binary.LittleEndian.PutUint32(b[24:], math.Float32bits(it.startMS))
		binary.LittleEndian.PutUint32(b[28:], math.Float32bits(it.endMS))
		if it.muted {
			binary.LittleEndian.PutUint16(b[18:], binary.LittleEndian.Uint16(b[18:])|flItemMuted)
		}
		// Fades: lengths in ms at +36 (in) and +44 (out); +56 is the curve word.
		// Straight fade-in = 0x0101 (from a hand-made test), straight fade-out = 0x1002
		// (reference project). Both together are OR-ed (0x1103, unverified).
		var curve uint16
		if it.fadeInMS > 0 {
			binary.LittleEndian.PutUint32(b[36:], math.Float32bits(it.fadeInMS))
			curve |= 0x0101
		}
		if it.fadeOutMS > 0 {
			binary.LittleEndian.PutUint32(b[44:], math.Float32bits(it.fadeOutMS))
			curve |= 0x1002
		}
		if curve != 0 {
			binary.LittleEndian.PutUint16(b[56:], curve)
		}
		plData = append(plData, b...)
	}
	pi := indexOfID(evs, 233, 0)
	if pi < 0 {
		return nil, "", errors.New("internal template is damaged")
	}
	if distinct { // keep the template's automation item (first 88 bytes), moved below the audio
		a := append([]byte{}, evs[pi].data[:88]...)
		binary.LittleEndian.PutUint16(a[12:], uint16(500-autoLane))
		plData = append(plData, a...)
	}
	evs[pi] = flEv{233, plData}

	// mixer: inserts, routing, send levels, volumes (the master is left as FL's default for now)
	mixNotes := plan.notes
	if len(plan.inserts) > 0 {
		if ne, err := applyMixer(evs, plan.master, plan.inserts); err != nil {
			mixNotes = append(mixNotes, "The mixer could not be written: "+err.Error())
		} else {
			evs = ne
			evs = applyPlaylistTracks(evs, plan.lines)
			for _, l := range plan.info {
				fmt.Fprintf(&report, "  %s\n", l)
			}
		}
	}
	for _, n := range mixNotes {
		fmt.Fprintf(&report, "  NOTE: %s\n", n)
	}

	// project tempo
	if ti := indexOfID(evs, 156, 0); ti >= 0 {
		binary.LittleEndian.PutUint32(evs[ti].data, uint32(math.Round(bpm*1000)))
	}

	if len(extra) > 0 {
		fmt.Fprintf(&report, "  Recovered %d takes on %d extra lines (best-guess positions)\n", len(extra), len(lines)-nRegular)
	}
	fmt.Fprintf(&report, "  %d audio clips on %d lines, %d sample channels\n", len(items), len(lines), len(chanOrder))
	if skippedEarly > 0 {
		fmt.Fprintf(&report, "  %d clips end before the song start and were skipped\n", skippedEarly)
	}
	if noFile > 0 {
		fmt.Fprintf(&report, "  %d clips had no source file recorded and were skipped\n", noFile)
	}
	if missing > 0 {
		fmt.Fprintf(&report, "  WARNING: %d clips point at audio files not found in:\n    %s\n", missing, o.AudioDir)
	}
	if len(items) == 0 {
		return nil, report.String(), errors.New("no audio clips could be placed")
	}
	return serializeFL(head, evs), report.String(), nil
}

// insertFor is the insert a playlist line feeds (0 = master).
func insertFor(p mixPlan, li int) int {
	if li < len(p.lineInsert) {
		return p.lineInsert[li]
	}
	return 0
}
