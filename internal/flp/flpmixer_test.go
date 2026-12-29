package flp

import (
	"bytes"
	"math"
	"testing"
)

// Rebuilding the template's own mixer (16 plain inserts, all routed to the master) must give
// back exactly the template's events.
func TestApplyMixerReproducesTemplate(t *testing.T) {
	_, evs, err := parseFLEvents(flpAudioBase)
	if err != nil {
		t.Fatal(err)
	}
	ins := make([]Insert, 16)
	for i := range ins {
		ins[i] = Insert{Routes: []InsertRoute{{Dest: 0}}}
	}
	got, err := applyMixer(evs, Insert{}, ins)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(evs) {
		t.Fatalf("event count %d, want %d", len(got), len(evs))
	}
	for i := range got {
		if got[i].id != evs[i].id || !bytes.Equal(got[i].data, evs[i].data) {
			t.Fatalf("event %d differs (id %d vs %d)", i, got[i].id, evs[i].id)
		}
	}
}

// Values read from FL Studio: 0 dB = 12800, plus points measured on a send knob.
func TestFLLevel(t *testing.T) {
	for _, c := range []struct {
		db   float64
		want uint32
	}{{0, 12800}, {-2, 11695}, {-4.3, 10460}, {-10, 7612}, {-13.5, 6063}, {-20, 3700}, {-40, 509}, {5.6, 16000}, {9, 16000}, {math.Inf(-1), 0}, {-144, 0}} {
		if got := FLLevel(c.db); got != c.want {
			t.Errorf("FLLevel(%v) = %d, want %d", c.db, got, c.want)
		}
	}
	// a value that was not used to build the curve: -7.2 dB read from FL Studio
	if got := FLLevel(-7.2); got < 8940 || got > 8995 {
		t.Errorf("FLLevel(-7.2) = %d, want about 8967", got)
	}
}

func TestApplyMixerRoutes(t *testing.T) {
	_, evs, _ := parseFLEvents(flpAudioBase)
	out, err := applyMixer(evs, Insert{Name: "Master 1", Color: "#47000B"}, []Insert{
		{Name: "A", Color: "#13355F", Fader: -7.2, Routes: []InsertRoute{{Dest: 2, Level: -10}, {Dest: 0}}},
		{Name: "B", Routes: []InsertRoute{{Dest: 0}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range out {
		if e.id == 236 {
			n++
		}
	}
	if n != 4 { // master + 2 + current, no empty inserts
		t.Fatalf("blocks %d", n)
	}
	i := indexOfID(out, 225, 0)
	if len(out[i].data) != 12*(1+32*4+1) { // global + 4 groups + one send row
		t.Fatalf("table rows %d", len(out[i].data)/12)
	}
}

func TestApplyMixerColorsAndMaster(t *testing.T) {
	_, evs, _ := parseFLEvents(flpAudioBase)
	out, err := applyMixer(evs, Insert{Name: "Master 1", Color: "#47000B"}, []Insert{{Name: "A", Color: "#13355F", Routes: []InsertRoute{{Dest: 0}}}})
	if err != nil {
		t.Fatal(err)
	}
	var cols [][]byte
	var names []string
	for _, e := range out {
		switch e.id {
		case 149:
			cols = append(cols, e.data)
		case 204:
			names = append(names, decodeU16z(e.data))
		}
	}
	if len(cols) != 2 || cols[0][0] != 0x47 || cols[0][2] != 0x0B || cols[1][0] != 0x13 || cols[1][2] != 0x5F {
		t.Fatalf("colours %v", cols)
	}
	if len(names) != 2 || names[0] != "Master 1" || names[1] != "A" {
		t.Fatalf("names %q", names)
	}
}

func decodeU16z(b []byte) string {
	var r []rune
	for i := 0; i+1 < len(b); i += 2 {
		c := rune(b[i]) | rune(b[i+1])<<8
		if c == 0 {
			break
		}
		r = append(r, c)
	}
	return string(r)
}

func TestApplyMixerBlockCount(t *testing.T) {
	_, evs, _ := parseFLEvents(flpAudioBase)
	out, err := applyMixer(evs, Insert{}, []Insert{{Name: "A"}, {Name: "B"}, {Name: "C"}})
	if err != nil {
		t.Fatal(err)
	}
	f := indexOfID(out, 236, 0)
	for k := f - 1; k >= f-4; k-- {
		if out[k].id == 103 {
			if n := int(out[k].data[0]) | int(out[k].data[1])<<8; n != 5 {
				t.Fatalf("block count %d, want 5", n)
			}
			return
		}
	}
	t.Fatal("no event 103")
}
