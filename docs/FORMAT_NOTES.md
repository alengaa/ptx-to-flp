# Format notes

Reverse-engineering notes gathered while building this tool. They may be
incomplete or wrong; corrections welcome.

## Pro Tools `.ptx`

- Header byte `0x12` selects an XOR scheme (`0x01` or `0x05`), byte `0x13` is
  its seed; the rest is de-obfuscated block by block (see `genXorDelta`).
- Blocks: `0x5a`, type (u16), size (u32), content type (u16). Payload starts 7
  bytes after the block start.
- Tempo map: content type `0x2028`, 61-byte records: 5-byte little-endian
  ticks (minus `0xE8D4A51000`) at +0, float64 BPM at +10.
- Audio file list: `0x1004` / `0x103a`. Regions: `0x100B`/`0x262A` containing
  `0x1008`/`0x2629`; name at +11, then (source offset, length, start) in samples.
- Playlists: `0x1054` > `0x1052` (one per mono channel) > `0x1050` > `0x104F`
  (region index at +4, start at +5, kind at +13; `0x03` = timeline clip).
- Placement kind byte (`0x104F` +13): 1, 2 and 3 are all real timeline clips.
  `0x1050` of size 48 has a fade flag at byte 46 (1 = fade marker, not a clip: its "region index" indexes the session's fade list, block `0x2630`, entries `0x262f`; 44-byte placements ending in `0x01` are fade markers too). A fade entry holds a flag byte (high nibble / low nibble = byte sizes of two lengths), the lengths in samples, then a type (1 crossfade, 2 fade-out, 3 fade-in); crossfades store half and full length. The marker position is the clip start (fade-in), the clip end (fade-out) or the cut (crossfade). Curve data follows the type and is not decoded.
- Broadcast WAV `bext` chunk: `TimeReference` (u64 at offset 338 of the chunk) is the
  sample position where Pro Tools recorded the file, equal to the region start.
- Session timecode origin: block `0x204D`, frame-rate code at +2, start frame
  at +11 (code `0x02` = 25 fps). Region starts include this origin.
- A region in the clip list is not necessarily on a playlist; deleted takes
  stay in the clip list with their stored start.

## FL Studio `.flp`

- `FLhd`/`FLdt`; event ids < 64 carry 1 byte, < 128 2 bytes, < 192 4 bytes,
  >= 192 a varint length. (Event 172 has a 3-byte value in FL 26.)
- 156 tempo (x1000), 64 new channel, 21 channel type, 203 name, 196 sample
  path, 219 levels (first int32 = pan), 233 playlist (88-byte items),
  234 automation points.

## Mixer

PTX: block `0x2624` holds one container per track (`0x261c` audio, `0x261e` aux, `0x261d` Master fader); `0x2619` is the name. Each `0x260d` is a routing, the first is the main output and the rest are sends; it holds `0x1029` (level, int32 in tenths of dB at +1, -144 dB = off) and `0x260e` (8-byte bus id at +12, path name at +36). The receiver of a bus is the track whose bytes contain the bus id. The playlist shown on a track: entries of the track list (`0x251a`) and the track header (`0x261b`) share a 4-byte key after the marker `35 81 09 00`; the entry holds the playlist name. Input paths are not readable for every track.

FLP: each insert is `[42][204 name]` then `236 98x10 235 165 166 49 154 147`. Event 235 has one byte per destination insert (0 = master). Event 225 is a table of 12-byte rows `[4 zero][param][kind][key u16][value u32]`: 32 rows per insert, volume at param `0xc0` (12800 = 0 dB, 16000 = +5.6 dB), send levels as rows with param = destination and kind `0x20`. Channel target insert: event 104.

### Colours and playlist tracks

PTX track colour: a palette position `24*row + column` (column 1-23, row 1-3), `0xFFFE` = default colour (nothing stored). Audio tracks: u16 little-endian right after the `0x2104` block of the track container (`01 XX XX ...`). Aux and Master tracks: u16 at +4 after the bytes `e0 3f 00 01` inside the container. Defaults: audio 22:3, aux 14:3, Master 8:3.

FLP: insert colour is event 149 (R, G, B, 0) placed before the insert's `42`; for the master it goes before its `42`, with the name event 204 after it. Playlist track info is event 238 (70 bytes): u32 track number from 1, RGB at 4..6, byte 46 = grouped with the track above, byte 49 = linked to an insert with its number as u32 at 53..56 (ffffffff = none; a grouped track is not linked itself). Event 43 after it is 1 when the track has a name, followed by event 239 with the UTF-16 name.

## Credit

See `NOTICE.md`.
