package flp

import (
	"testing"

	"github.com/alengaa/ptx-to-flp/internal/ptx"
)

func TestPlanMixerBasic(t *testing.T) {
	m := &ptx.Mixer{Master: 0, Tracks: []ptx.MixTrack{
		{Name: "Master 1", Kind: "master", Color: "#47000B", Out: &ptx.MixRoute{Path: "A 1-2", Dest: -1}},
		{Name: "Gtr", Kind: "audio", Color: "#13355F", Fader: -3, Out: &ptx.MixRoute{Path: "A 1-2", Dest: 0}},
		{Name: "Unused", Kind: "audio", Out: &ptx.MixRoute{Path: "A 1-2", Dest: 0}},
		{Name: "Odd", Kind: "audio", Out: &ptx.MixRoute{Path: "3-4", Dest: -1}},
		{Name: "Empty", Kind: "audio", Out: &ptx.MixRoute{Path: "A 1-2", Dest: 0}},
	}}
	lines := []ptx.AudioLine{
		{Name: "Gtr", Clips: []ptx.AudioClip{{File: "a.wav"}}},
		{Name: "Odd", Clips: []ptx.AudioClip{{File: "b.wav"}}},
		{Name: "Unused", Clips: []ptx.AudioClip{{File: "c.wav", Muted: true}}}, // muted clips still count
	}
	p := planMixer(m, lines, 3)
	if len(p.inserts) != 3 { // the Master fader is the FL master, not an insert; "Empty" has no clips
		t.Fatalf("inserts = %d", len(p.inserts))
	}
	if p.lineInsert[0] != 1 || p.lineInsert[1] != 2 || p.lineInsert[2] != 3 {
		t.Fatalf("lineInsert = %v", p.lineInsert)
	}
	if p.master.Name != "Master 1" || p.master.Color != "#47000B" {
		t.Fatalf("master %+v", p.master)
	}
	if p.inserts[0].Color != "#13355F" || p.inserts[0].Routes[0].Dest != 0 {
		t.Fatalf("routing wrong: %+v", p.inserts)
	}
	if p.inserts[1].Routes[0].Dest != 0 || len(p.notes) != 1 {
		t.Fatalf("odd track: %+v notes %v", p.inserts[1], p.notes)
	}
}

func TestPlanMixerGroupAndBus(t *testing.T) {
	m := &ptx.Mixer{Master: 0, Tracks: []ptx.MixTrack{
		{Name: "Master 1", Kind: "master", Out: &ptx.MixRoute{Path: "A 1-2", Dest: -1}},
		{Name: "Inst L", Kind: "audio", Out: &ptx.MixRoute{Path: "A 1-2", Dest: 0}},
		{Name: "Vox", Kind: "audio", Out: &ptx.MixRoute{Path: "Bus", Dest: -2, Dests: []int{3, 4}},
			Sends: []ptx.MixRoute{{Path: "Fx", Level: -6, Dest: 3}}},
		{Name: "Dry", Kind: "aux", Out: &ptx.MixRoute{Path: "A 1-2", Dest: 0}},
		{Name: "Wet", Kind: "aux", Out: &ptx.MixRoute{Path: "A 1-2", Dest: 0}},
	}}
	lines := []ptx.AudioLine{
		{Name: "Inst L", Clips: []ptx.AudioClip{{File: "a.wav"}}},
		{Name: "Inst L", Clips: []ptx.AudioClip{{File: "b.wav"}}},
		{Name: "Vox", Clips: []ptx.AudioClip{{File: "c.wav"}}},
	}
	p := planMixer(m, lines, 3)
	if !p.lines[1].grouped || p.lines[0].grouped || p.lines[2].grouped {
		t.Fatalf("grouping %+v", p.lines)
	}
	if len(p.inserts) != 4 { // Inst L, Vox, Dry, Wet
		t.Fatalf("inserts %+v", p.inserts)
	}
	vox := p.inserts[1]
	if len(vox.Routes) != 2 || vox.Routes[0].Dest != 3 || vox.Routes[1].Dest != 4 {
		t.Fatalf("bus routes %+v", vox.Routes)
	}
	if vox.Routes[0].Level != 0 {
		t.Fatalf("%+v", vox.Routes)
	}
}

func TestPlanMixerPlaylistName(t *testing.T) {
	m := &ptx.Mixer{Master: -1, Tracks: []ptx.MixTrack{
		{Name: "Track A", Playlist: "Take 3", Kind: "audio", Out: &ptx.MixRoute{Path: "1-2", Dest: -1}},
	}}
	lines := []ptx.AudioLine{{Name: "Take 3", Clips: []ptx.AudioClip{{File: "a.wav"}}}}
	p := planMixer(m, lines, 1)
	if len(p.inserts) != 1 || p.lineInsert[0] != 1 {
		t.Fatalf("%+v", p)
	}
}
