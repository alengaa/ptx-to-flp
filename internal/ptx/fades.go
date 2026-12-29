package ptx

// Fades. Pro Tools keeps one session-wide list of fades (block 0x2630, entries 0x262f); each
// entry is a fade-in, a fade-out or a crossfade with its length in samples. A fade is put on
// the timeline by a small marker placement (44-byte placements ending in 0x01) whose "region
// index" is the index into that list and whose position is the fade's anchor: the start of
// the clip for a fade-in, the end of the clip for a fade-out and the cut for a crossfade.
// Curve shapes (the data after the type bytes) are not read: every fade comes out straight.

const (
	fadeCross = 1
	fadeOut   = 2
	fadeIn    = 3
)

type ptFade struct {
	kind byte
	a, b int64 // samples; crossfades store the half length in a and the full length in b
}

type fadeMarker struct {
	pos int64
	idx int
}

func readFadeList(d []byte, top []*pblock) []ptFade {
	var out []ptFade
	for _, blk := range findByCT(top, 0x2630) {
		for _, k := range blk.kids {
			if k.ct != 0x262f {
				continue
			}
			s, e := k.off+2, k.off+k.size
			if e > len(d) || e-s < 14 {
				out = append(out, ptFade{})
				continue
			}
			flag := int(d[s+5])
			hi, lo := flag>>4, flag&15
			p := s + 8
			if p+hi+lo+1 > e {
				out = append(out, ptFade{})
				continue
			}
			le := func(from, n int) int64 {
				var v int64
				for i := n - 1; i >= 0; i-- {
					v = v<<8 | int64(d[from+i])
				}
				return v
			}
			out = append(out, ptFade{kind: d[p+hi+lo], a: le(p, hi), b: le(p+hi, lo)})
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

func near(a, b int64, sr int) bool {
	t := int64(sr / 200) // 5 ms
	if a > b {
		return a-b <= t
	}
	return b-a <= t
}

// applyFades puts the session's fades on the clips of one line. Fade-ins and fade-outs only
// set a length. A crossfade makes the two clips overlap (the incoming one starts earlier and
// the outgoing one runs longer), centered on the cut, and gives both the overlap as fade.
func applyFades(clips []AudioClip, markers []fadeMarker, fades []ptFade, sr int) int {
	n := 0
	for _, m := range markers {
		if m.idx < 0 || m.idx >= len(fades) {
			continue
		}
		f := fades[m.idx]
		in, out := -1, -1
		for i, c := range clips {
			if near(c.Start, m.pos, sr) && (in < 0 || c.Start >= clips[in].Start) {
				in = i
			}
			if near(c.Start+c.Length, m.pos, sr) {
				out = i
			}
		}
		switch f.kind {
		case fadeIn:
			if in >= 0 && f.a > 0 {
				clips[in].FadeIn = f.a
				n++
			}
		case fadeOut:
			if out >= 0 && f.a > 0 {
				clips[out].FadeOut = f.a
				n++
			}
		case fadeCross:
			total := f.b
			if total <= 0 {
				total = 2 * f.a
			}
			half := total / 2
			if half <= 0 {
				continue
			}
			if in >= 0 && out >= 0 && in != out && !clips[in].Muted && !clips[out].Muted {
				hIn := half
				if hIn > clips[in].SrcOffset {
					hIn = clips[in].SrcOffset
				}
				clips[in].Start -= hIn
				clips[in].Length += hIn
				clips[in].SrcOffset -= hIn
				clips[out].Length += half
				clips[in].FadeIn = hIn + half
				clips[out].FadeOut = hIn + half
				n++
			} else if in >= 0 {
				clips[in].FadeIn = half
				n++
			} else if out >= 0 {
				clips[out].FadeOut = half
				n++
			}
		}
	}
	return n
}
