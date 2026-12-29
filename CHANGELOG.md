# Changelog

Versioning follows [Semantic Versioning](https://semver.org). While the major
version is 0, anything may change. Pre-releases are tagged `-alpha.N`, then
`-beta.N`, then stable.

## [1.2.0-alpha.5]

- The FL Studio master takes the name and colour of the Pro Tools Master fader again (the earlier crashes were the block-count bug, not the master).

## [1.2.0-alpha.4]

- Fix: FL Studio crashed (or refused to read the file) when the session needed more or fewer inserts than 16. The number of mixer blocks that FL stores in the project is now written correctly.

## [1.2.0-alpha.3]

- The FL Studio master is left as FL's default (no name, no color) while the way FL stores a renamed/colored master is checked; it may have caused crashes. Everything that sends to it is still routed to it.

## [1.2.0-alpha.2]

- Fix: FL Studio could crash on projects with coloured inserts. The "has colour" byte of each insert is now written like FL Studio does (it was 0 next to a colour).
- Inserts fed by a playlist track now carry FL's "linked" flag.

## [1.2.0-alpha.1]

Track colors and playlist-track links.

- Track colors are read from the session (Pro Tools stores a palette position per track; the default colour of each kind of track is used when none is stored) and written to the FL Studio inserts. The hex values come from the Pro Tools 12.5 palette as shown on screen.
- A track gets an insert when it has audio clips placed on it, muted ones included. Tracks without clips are ignored (as before, buses and effects they feed are created). Recovered takes never get an insert.
- The Pro Tools Master fader is now the FL Studio master itself (named and coloured like it); it is no longer an extra insert. A second Master fader, if a session has one, becomes a normal insert.
- No more empty extra inserts.
- Playlist tracks that feed an insert get the insert's name and colour and are linked to it; the second line of a pair on the same insert (e.g. an L/R pair) is grouped with the first.
- A bus that feeds several tracks is routed to each of them, every one with the send's own level.

## [1.1.0-alpha.2]

- Mixer: the link between the track list and the mixer tracks is now read from the 8-byte track id (the older 4-byte marker only worked in some sessions), so playlists whose name differs from the track name find their tracks.
- Mixer: inserts are named like the tracks in the Pro Tools track list.
- Mixer: the insert list is filled up to the same number of inserts as FL Studio's own projects, so FL no longer shows the last block as an extra "Insert N" strip next to the master.
- Track colors are not translated yet (the color code is not decoded).

## [1.0.0-alpha.2]

- Mixer: playlist lines are now matched to tracks through the track list (a track's playlist often has another name than the track, e.g. a vocal track showing the playlist of a take). Before, those tracks got no insert.
- Mixer: inserts are ordered like the playlist lines (tracks with clips first), then buses and effects, the Master fader last.

## [1.0.0-alpha.1]

New major version: tracks and the mixer. Still alpha, so check the result in FL Studio.

- New menu option "Translate tracks to mixer inserts" (off by default; CLI: `mixer 1`).
- Only tracks with at least one audible audio clip (not muted, not a recovered take, not a playlist on no track) get an insert, plus every track they send to (buses, effects, the Master fader). Inserts are named like the tracks, clips are routed to their insert, routing between inserts, send levels and faders are copied.
- The Pro Tools Master fader becomes an insert named after it, routed to the FL Studio master. Tracks that go to another output than the Master fader's path are sent to the FL master and reported in a message box.
- Not translated yet: pan, mute and solo of tracks, several playlists on one track.

## [0.1.0-alpha.20]

- Fade-ins are now written as straight lines (they were "smooth" curves before). A clip with both a fade-in and a fade-out uses both settings (not yet verified in FL).

## [0.1.0-alpha.19]

- Fades now work in sessions with 48-byte placements too: the "fade pieces" were really fade markers (they pointed into the fade list, not at audio). They are read as fades and never placed as clips, so the stray instrumental bits and old takes between the takes are gone for good.
- Removed the "Include fade pieces" menu option.

## [0.1.0-alpha.18]

- "Include fade pieces" is now off by default: those placements (bits of the instrumental and old takes sitting on take lines) showed up between the real takes.
- Renders of the instrumental (for example `<beat>-VARI_03.L`) are dropped from take lines even when fade pieces are on.
- A take line is no longer panned to one side because its first piece is an instrumental half (`.L` / `.R`).

## [0.1.0-alpha.17]

- Fades are now read from the session: fade-ins and fade-outs (length) and crossfades. The session keeps one list of fades plus small markers that put them on the timeline.
- Fade-ins and fade-outs are written as FL clip fades with the exact length.
- Crossfades become a centered overlap: the incoming clip starts earlier and the outgoing clip runs longer, both with a fade of the overlap length. Crossfades between muted clips are skipped.
- All fades come out with a straight curve; arched curves are not read yet.

## [0.1.0-alpha.16]

- Fixed the 1-tick gaps between clips that touch in Pro Tools: starts and ends now round the same way, so touching clips land on the same tick. The sub-tick difference goes into the source offset, so the audio stays on its exact time.

## [0.1.0-alpha.15]

- Fixed takes being chopped wrongly when a muted clip overlaps an unmuted one: the unmuted clip (Pro Tools kind 1) now stays on top at full length, and the muted take only shows where it sticks out. The result is muted start, unmuted main part, muted end, with no gaps between the pieces.

## [0.1.0-alpha.14]

- The manually set tempo now always wins over the tempo automation.
- New menu option "Ask when the project has tempo automation" (off by default): when on, a new dark window shows both tempos as two cards and you click the one to keep.
- Removed the "ignore a lone default 120 BPM change" menu option (superseded). CLI: `tempo auto` keeps the automation.

## [0.1.0-alpha.13]

- When the tempo automation and the manually set tempo of a session disagree, the program now asks which to keep (the answer is remembered for that file). Nothing is guessed or replaced automatically anymore.
- The tempo automation is kept untouched by default, even a change back to 120. "Ignore a lone default 120 BPM tempo change" is now OFF by default.
- CLI: `tempo manual` uses the manually set tempo.

## [0.1.0-alpha.12]

- Fix: a track whose name merely ends in "L" or "R" (e.g. "Low L") was hard-panned. Panning now depends on the audio files (.L / .R halves), never on the track name.
- Fix: a single tempo change to Pro Tools' default 120 BPM after a different starting tempo (a leftover in some constant-tempo sessions) is ignored, so a 150 BPM project no longer gets a bogus 120 BPM automation. Menu option "Ignore a lone default 120 BPM tempo change" (on by default) turns it off.

## [0.1.0-alpha.11]

- Fix: sessions whose tempo ruler was never edited (only Pro Tools' default 120 BPM event) now use the session's manual tempo, so a 150 BPM project no longer converts at 120. The summary says when this happens.

## [0.1.0-alpha.10]

- Fix: two lines that merely share a track name (separate mono take lines) were panned hard left/right. Only real split-stereo pairs (files ending in .L / .R, or identical clips) are panned now.
- All options in the menu are on by default.

## [0.1.0-alpha.9]

- New dark interface. Main window: session box, the two select buttons, Create FLP and the result box.
- Options moved to a hamburger menu (top right): song start bar, number of lines / all lines, recover takes, fade pieces, WAVs not in the .ptx, open folder when done.
- Explorer opens with the new .flp selected when a conversion finishes (on by default, can be switched off in the menu).
- Changing an option re-reads the session summary.

## [0.1.0-alpha.8]

- Fix: "Select project folder..." now really opens the Explorer-style dialog (a typo in the dialog's interface ID made it fall back to the old tree). The fallback is now the regular file window.
- Clips muted in Pro Tools are placed muted in the FLP (the flag lives in the placement reference).
- A project folder with several .ptx files asks "Which PTX project would you like to use?".

## [0.1.0-alpha.7]

- "Select project folder..." now opens the same Explorer-style dialog as the .ptx picker (in folder mode); the old tree dialog is only a fallback.

## [0.1.0-alpha.6]

- Fix: pieces of the instrumental no longer show up on take lines (fade-flagged pieces of a file that is also placed normally on another line are dropped, even with "Include fade pieces" on).
- Fix: renders derived from a placed file (e.g. `<beat>-VariFi_01.wav`) are no longer recovered as takes.

## [0.1.0-alpha.5]

- Clips on playlists that are not on any track of the session (Pro Tools does not play them) are now placed muted, like recovered takes. Nothing is muted if that would mute every line.

## [0.1.0-alpha.4]

- Fix: "Select project folder..." did nothing (the button was never wired to its handler).
- Fix: overlapping clips no longer lose Pro Tools' real structure; kind 2 placements sit underneath their neighbours instead of "later start wins".
- Recovered and found takes are now placed muted.

## [0.1.0-alpha.3]

- Fix: "Select project folder..." did nothing (the folder dialog needs COM initialised).
- WAVs that cannot be placed in folder mode are now listed with the reason.

## [0.1.0-alpha.2]

- **Fix: missing clips.** Placements of kind 1 and 2 are real timeline clips and
  were being ignored (e.g. alternate takes, and the first section of an
  instrumental). All kinds are read now; the result matches the reference parser's
  clip count on every test session.
- Placements flagged as fade pieces are skipped by default; new checkbox to include them.
- **Two input modes.** "Select .ptx file" (limited: only what the `.ptx` contains)
  and "Select project folder". Folder mode finds the `.ptx` (most recently saved if
  there are several), then `Audio Files/`; if that is missing it looks for WAVs in the
  folder itself, and otherwise asks you for the folder. Dropping a file or a folder
  on the window picks the mode.
- Folder mode warns when the audio folder has WAVs the `.ptx` does not know (older
  save) and can optionally place them from the recording timestamp stored in the WAV
  (Broadcast WAV `bext` chunk).

## [0.1.0-alpha.1]

First public alpha.

- Extract project BPM and tempo automation from a `.ptx`.
- Create an `.flp` with the tempo and a linked tempo-automation clip.
- Copy audio clip placements of the first N playlist lines (or all) into the FLP
  playlist, sample-accurate, hard-panned L/R for split stereo material.
- "Song starts at bar" offset.
- **New:** optional recovery of unplaced takes. Regions that exist in the
  session's clip list but are on no playlist are placed on extra lines at the
  position stored in the region (best guess).
- Handles Pro Tools file names that start with a space, which FL Studio trims.
- Project restructured into `cmd/` and `internal/` packages.

### Known limitations

- Muted clips are not muted in the FLP.
- Only 25 fps session timecode origins are verified.
- Tested with Pro Tools 12-format sessions and FL Studio 26.
