package ptx

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func record(ticks uint64, bpm float64) []byte {
	r := make([]byte, 61)
	v := zeroTicks + ticks
	for i := 0; i < 5; i++ {
		r[i] = byte(v >> (8 * i))
	}
	binary.LittleEndian.PutUint64(r[10:], math.Float64bits(bpm))
	return r
}

// buildSynthetic assembles an encrypted PTX holding one tempo block built from
// the given records (layout per third-party notes; NOT from a real automated session).
func buildSynthetic(t *testing.T, events []TempoEvent) string {
	var payload []byte
	payload = append(payload, 0x28, 0x20)
	payload = append(payload, []byte("Tempo")...)
	payload = append(payload, make([]byte, 40)...)
	for _, e := range events {
		payload = append(payload, record(e.Ticks, e.BPM)...)
	}
	payload = append(payload, make([]byte, 8)...)
	plain := make([]byte, 0x14)
	copy(plain, "\x030010111100101")
	plain[0x12] = 0x05
	plain[0x13] = 0x3c
	plain = append(plain, make([]byte, 33)...)
	plain = append(plain, 0x5a, 0x28, 0x00)
	plain = binary.LittleEndian.AppendUint32(plain, uint32(len(payload)))
	plain = append(plain, payload...)
	plain = append(plain, make([]byte, 20)...)

	xd := genXorDelta(0x3c, 11, true)
	enc := make([]byte, len(plain))
	copy(enc, plain[:0x14])
	for i := 0x14; i < len(plain); i++ {
		enc[i] = plain[i] ^ byte(((i>>12)&0xff)*xd)
	}
	p := filepath.Join(t.TempDir(), "synthetic.ptx")
	if err := os.WriteFile(p, enc, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSyntheticAutomation(t *testing.T) {
	in := []TempoEvent{{0, 120}, {16 * TicksPerBeat, 60}, {32 * TicksPerBeat, 90.5}}
	r, err := ExtractTempo(buildSynthetic(t, in))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Events) != 3 {
		t.Fatalf("got %+v", r.Events)
	}
	for i := range in {
		if r.Events[i] != in[i] {
			t.Fatalf("event %d: got %+v want %+v", i, r.Events[i], in[i])
		}
	}
	out := r.Format()
	for _, want := range []string{"Tempo automation: YES - 3 tempo events", "5|1.000", "0:08.000", "0:24.000", "90.5"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	t.Log("\n" + out)
}

func TestRampManyEvents(t *testing.T) {
	var in []TempoEvent
	for i := 0; i < 276; i++ {
		in = append(in, TempoEvent{uint64(i) * TicksPerBeat / 4, 90 + float64(i)*30/276})
	}
	r, err := ExtractTempo(buildSynthetic(t, in))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Events) != 276 {
		t.Fatalf("got %d events", len(r.Events))
	}
}

func TestRejectsNonPTX(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.ptx")
	os.WriteFile(p, []byte(strings.Repeat("hello world ", 10)), 0o600)
	if _, err := ExtractTempo(p); err == nil {
		t.Fatal("expected error")
	}
}

func TestResolveOverlapsKind2SitsUnderneath(t *testing.T) {
	const sr = 44100
	clips := []AudioClip{
		{RegionName: "a", Start: 1000, Length: 4000, Kind: 1},
		{RegionName: "b", Start: 3000, Length: 4000, Kind: 2},
		{RegionName: "c", Start: 6000, Length: 4000, Kind: 3},
	}
	out, _ := resolveOverlaps(clips, sr)
	if len(out) != 3 {
		t.Fatalf("want 3 clips, got %d: %+v", len(out), out)
	}
	if out[0].Start != 1000 || out[0].Length != 4000 {
		t.Errorf("kind 1 clip must stay whole: %+v", out[0])
	}
	if out[1].Start != 5000 || out[1].Length != 1000 || out[1].SrcOffset != 2000 {
		t.Errorf("kind 2 clip must be cut by both neighbours: %+v", out[1])
	}
	if out[2].Start != 6000 || out[2].Length != 4000 {
		t.Errorf("kind 3 clip must stay whole: %+v", out[2])
	}
}

func TestDropBackingFadesAndDerivedFiles(t *testing.T) {
	lines := []AudioLine{
		{Name: "beat", Clips: []AudioClip{{File: "beat.wav"}}},
		{Name: "take", Clips: []AudioClip{
			{File: "beat.wav", Fade: true},
			{File: "take1.wav", Fade: true},
		}},
	}
	dropBackingFades(lines)
	if len(lines[0].Clips) != 1 || len(lines[1].Clips) != 1 || lines[1].Clips[0].File != "take1.wav" {
		t.Fatalf("unexpected result: %+v", lines)
	}
	placed := map[string]bool{"beat.wav": true}
	if !derivedFromPlaced("beat-VariFi_01.wav", placed) || derivedFromPlaced("other.wav", placed) {
		t.Fatal("derived file detection is wrong")
	}
}

func TestTempoConflict(t *testing.T) {
	r := &Result{Events: []TempoEvent{{Ticks: 0, BPM: 94}, {Ticks: 4 * TicksPerBeat, BPM: 120}}, Manual: 144}
	if !r.HasConflict() {
		t.Fatal("94/120 against a manual 144 is a conflict")
	}
	r2 := &Result{Events: []TempoEvent{{Ticks: 0, BPM: 140.3351}, {Ticks: 9 * TicksPerBeat, BPM: 93}}, Manual: 93}
	if !r2.HasConflict() {
		t.Fatal("an automation that ends on the manual tempo still differs from a constant manual tempo")
	}
	r3 := &Result{Events: []TempoEvent{{Ticks: 0, BPM: 150}}, Manual: 150}
	if r3.HasConflict() {
		t.Fatal("a constant tempo equal to the manual tempo is no conflict")
	}
	r.UseManual()
	if len(r.Events) != 1 || r.Events[0].BPM != 144 || r.Note == "" {
		t.Fatalf("UseManual: %+v", r)
	}
}

func TestStrayDefaultTempoIgnored(t *testing.T) {
	mk := func() *Result {
		return &Result{Events: []TempoEvent{{Ticks: 0, BPM: 150}, {Ticks: 16 * TicksPerBeat, BPM: 120}}}
	}
	IgnoreDefaultTempoChange = true
	defer func() { IgnoreDefaultTempoChange = false }()
	r := mk()
	dropStrayDefaultTempo(r)
	if len(r.Events) != 1 || r.Note == "" {
		t.Fatalf("lone default 120 change should be ignored: %+v", r)
	}
	IgnoreDefaultTempoChange = false
	r = mk()
	dropStrayDefaultTempo(r)
	if len(r.Events) != 2 {
		t.Fatal("must keep the event when the option is off")
	}
	IgnoreDefaultTempoChange = true
	r = &Result{Events: []TempoEvent{{Ticks: 0, BPM: 150}, {Ticks: 16 * TicksPerBeat, BPM: 100}}}
	dropStrayDefaultTempo(r)
	if len(r.Events) != 2 {
		t.Fatal("a real change must stay")
	}
}

func TestResolveOverlapsKind1StaysOverKind3(t *testing.T) {
	sr := 1000
	in := []AudioClip{
		{RegionName: "a", Start: 0, Length: 1000, Kind: 3, Muted: true},
		{RegionName: "b", Start: 1000, Length: 4000, Kind: 1},
		{RegionName: "c", Start: 1200, Length: 4200, Kind: 3, Muted: true},
	}
	out, _ := resolveOverlaps(in, sr)
	if len(out) != 3 || out[1].RegionName != "b" || out[1].Length != 4000 ||
		out[2].RegionName != "c" || out[2].Start != 5000 || out[2].Length != 400 || out[2].SrcOffset != 3800 {
		t.Fatalf("unexpected %+v", out)
	}
}

func TestApplyFadesCrossfadeCentered(t *testing.T) {
	sr := 48000
	clips := []AudioClip{
		{RegionName: "a", Start: 0, Length: 48000, SrcOffset: 0},
		{RegionName: "b", Start: 48000, Length: 48000, SrcOffset: 48000},
	}
	fades := []ptFade{{kind: fadeCross, a: 2400, b: 4800}, {kind: fadeOut, a: 9600}, {kind: fadeIn, a: 4800}}
	n := applyFades(clips, []fadeMarker{{48000, 0}, {96000, 1}, {0, 2}}, fades, sr)
	if n != 3 {
		t.Fatalf("applied %d", n)
	}
	a, b := clips[0], clips[1]
	if b.Start != 45600 || b.SrcOffset != 45600 || b.Length != 50400 || b.FadeIn != 4800 ||
		a.Length != 50400 || a.FadeOut != 4800 || a.FadeIn != 4800 || b.FadeOut != 9600 {
		t.Fatalf("unexpected %+v %+v", a, b)
	}
}

func TestDerivedFromPlacedStereoHalves(t *testing.T) {
	placed := map[string]bool{"Beat X.L.wav": true, "Beat X.R.wav": true}
	for _, f := range []string{"Beat X-VARI_03.L.wav", "Beat X-REV_04.R.wav"} {
		if !derivedFromPlaced(f, placed) {
			t.Errorf("%s should be a render of the beat", f)
		}
	}
	if derivedFromPlaced("Take.07_21.wav", placed) {
		t.Error("a take is not a render")
	}
}
