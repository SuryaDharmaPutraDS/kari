# Keybindings Reference

All keybindings are active inside the Kari TUI. Context-sensitive keys are available on their respective screens.

---

## Global Keys

| Key | Action |
| --- | --- |
| `q`, `Ctrl+C` | Quit Kari |
| `Ctrl+H` | Return to Home / Search view from any screen |
| `Ctrl+P` | Cycle active media player (`mpv` → `iina` → `vlc`) |
| `Ctrl+D` | Toggle the real-time debug log overlay |
| `?` | Toggle keybinding cheat sheet overlay |

---

## Navigation & Search (Home / Results)

| Key | Action |
| --- | --- |
| `Space` | Focus search input (or execute search query) |
| `Enter` | Select title / open series / play stream |
| `Esc` | Blur search box (switches to control mode) / go back |
| `Tab` | Switch active content category forward (`Anime` → `Cartoon` → `Live` → `Manga` → `Movies` → `TV` → `Jellyfin`) |
| `Shift+Tab` | Switch active content category backward |
| `1` – `7` | Jump directly to category (in control mode, when search input is blurred) |
| `j` / `k` or `↓` / `↑` | Move cursor down / up |
| `g` / `G` | Jump to top / bottom of list |
| `/` | Enter list filter mode to narrow results |
| `h` | Open Watch History |
| `H` (or `Ctrl+H`) | Go back to the Home dashboard from any screen |
| `s` | Open Settings |
| `d` | Open Downloads screen |
| `f` | Save / unsave the highlighted title to the watchlist (results, episodes, chapters, preview) |

---

## Home Dashboard

Shown under the search box when there is something for the current mode:
**Continue watching / reading**, **Airing today** (Anime & TV), **Watchlist**
and **Recent searches**.

| Key | Action |
| --- | --- |
| `↓` (from an empty search box), `j` / `k` | Move through dashboard rows |
| `↑` on the first row | Back to the search box |
| `Enter` | Resume / open the row (saved titles and recent searches run a search) |
| `Delete`, `Backspace` | Remove a watchlist title or recent search |

---

## Series & Episode View

| Key | Action |
| --- | --- |
| `[` | Switch to previous season (multi-season TV & Anime) |
| `]` | Switch to next season |
| `Enter` | Select episode / resolve streams |
| `a` | Toggle Sub / Dub audio track (Anime mode; kept for following episodes) |
| `m` | Toggle episode marked as watched / unwatched |
| `t` | Show anime airing status and episode count overlay |
| `Space` | Toggle multi-select checkbox for batch download |
| `0`–`9` | Type an episode number to jump to it (`Enter` plays, `Esc` cancels) |
| `↑` on the first / `↓` on the last episode | Wrap to the other end of the list (mouse wheel stops at the ends) |
| `Ctrl+A` | Select all episodes for batch download |
| `Ctrl+D` | Deselect all episodes |
| `D` | Start batch download of selected episodes |
| `Esc` | Return to search results |

---

## Stream Preview Page

| Key | Action |
| --- | --- |
| `Enter`, `p` | Launch media player with currently selected stream source |
| `j` / `k` or `↓` / `↑` | Move cursor between available stream resolutions and mirrors |
| `r` | Restart episode from 00:00 (discards saved resume timestamp) |
| `R` | Retry failed provider stream resolution |
| `a` | Toggle Sub / Dub audio mode (kept for following episodes) |
| `A` | Toggle auto-play next episode on/off |
| `n` | Play next episode |
| `m` | Mark current episode as watched |
| `d` | Go to downloads screen |
| `D` | Queue selected stream for download |
| `Esc` | Return to episode list |

---

## Manga Chapter List

| Key | Action |
| --- | --- |
| `D` | Save the selected chapter for offline reading (`.cbz` in `<download dir>/manga`) |
| `B` | Save the selected chapter and the next 9 |
| `d` | Open the Downloads screen on the Manga tab (saving progress, saved series) |
| `d` | Open the Downloads screen on the Manga tab (saving progress, saved series) |
| `0`–`9` | Type a chapter number to jump to it (`Enter` reads, `Esc` cancels) |
| `↑` on the first / `↓` on the last chapter | Wrap to the other end of the list |

Saved chapters show `⤓`, open from the archive without network, and are listed under **Downloaded (offline)** on the Manga home screen.

---

## In-Terminal Manga Reader

| Key | Action |
| --- | --- |
| `l`, `→`, `Space`, `↓`, `PgDn` | Next page (`←` / `h` in right-to-left mode) |
| `h`, `←`, `↑`, `PgUp` | Previous page (`→` / `l` in right-to-left mode) |
| Next page on the last page, twice | Continue into the next chapter (same for previous) |
| `n` / `]` | Next chapter |
| `p` / `[` | Previous chapter |
| `0`–`9`, then `Enter` | Go to page number (`Esc` cancels) |
| `r` | Toggle right-to-left reading (remembered) |
| `b` | Bookmark the current page (★ in the footer); bookmarks are listed on the Manga home screen, `Enter` opens one, `Del` removes it |
| `a` | Load every page of the chapter now instead of a few ahead (per chapter) |
| `v` | Toggle vertical (webtoon) mode: pages stack and scroll continuously (remembered) |
| Mouse wheel, `↓` / `↑`, `j` / `k` | Vertical mode: scroll down / up |
| `Space` / `PgDn`, `PgUp` | Vertical mode: one screen down / up |
| `+` / `-` | Zoom in / out, 40–300% (vertical mode: wider / narrower pages); remembered |
| `0` | Reset zoom / page width to 100% |
| `↓` / `↑`, `j` / `k` on a zoomed-in page | Scroll within the page; at its edge, turn to the next / previous page |
| `→` / `←` | Vertical mode: jump to the next / previous page |
| Scroll past the last page, pause, scroll again | Vertical mode: continue into the next chapter |
| `g` / `G` | First / last page |
| `Esc` | Exit reader and return to chapter list |

---

## Watch History (`h`)

| Key | Action |
| --- | --- |
| `Tab` | Switch between **Continue** and **Finished** buckets |
| `Enter` | Resume selected title from saved timestamp |
| `m` | Toggle marked as watched |
| `d` | Remove selected title from history |
| `D` | Clear all watch history (prompts confirmation) |
| `Esc` | Return to previous screen |

---

## Settings Screen (`s`)

| Key | Action |
| --- | --- |
| `Tab` | Cycle through Settings category tabs |
| `Shift+Tab` | Cycle Settings category tabs backward |
| `1` – `7` | Jump directly to category tab (1: Playback, 2: Languages, 3: Anime, 4: Modes, 5: Providers, 6: Accounts, 7: Interface) |
| `j` / `k` or `↓` / `↑` | Move cursor between settings |
| `h` / `l` or `←` / `→` | Change selected value / toggle provider |
| `Enter`, `Space` | Select / edit / activate toggle |
| `J` / `K` (or `Shift+↓` / `Shift+↑`) | Reorder content modes (under Modes tab) |
| `Esc` | Save and exit Settings |

Selecting **Audio languages** or **Subtitle language** opens a full-screen picker. `↑`/`↓` (`j`/`k`) move, `Home`/`End` jump to the first/last row, and `PgUp`/`PgDn` page. In the audio picker `Space` toggles the highlighted language and `Enter`/`Esc` close it. In the subtitle picker `Enter`/`Space` selects the highlighted row (Any / Off / a language) and closes it, while `Esc` cancels. Global shortcuts are ignored while a picker is open.

---

## Downloads Screen (`d`)

| Key | Action |
| --- | --- |
| `1` – `7` | Tab: All, Anime, Manga, Movies, Series, Cartoon, Other (opens on the current mode's tab) |
| `Tab` / `Shift+Tab`, `→` / `←` | Next / previous tab |
| `p` | Pause / resume active download |
| `Enter` | Play completed download; on a saved manga, open its chapters offline |
| `o` | Open the current tab's download folder in the file manager |
| `x` | Cancel active download / Delete completed file from disk (2×) |
| `X` | Cancel all downloads (2×) |
| `j` / `k` or `↓` / `↑` | Move cursor between download items |
| `g` / `G`, `Home` / `End` | Jump to first / last item |
| `PgUp` / `PgDn`, `Ctrl+U` / `Ctrl+D` | Page up / down, half page scroll |
| `Esc` | Return to previous screen |
