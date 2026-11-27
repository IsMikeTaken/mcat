# mcat UI component migration plan

## Shipped in 1.0.0-beta8

The reader now uses Bubbles Tree for Files, a viewport for Help and shared table panels for Links,
Lint and Heading Jump. Link and lint details have their own scroll position. Both theme choosers use
the same filterable list. Settings uses staged Huh fields, shared confirmations, a viewport for the
form’s scroll position and a Lip Gloss canvas for the colour sliders. Document tables and CLI help
use Lip Gloss tables. See the [reader shortcuts](usage.md) and [settings controls](configuration.md).

## Editable surfaces

| Surface | Controls available today | Component and evidence |
|---------|--------------------------|------------------------|
| Theme and colours | Edit the custom theme name, base, Markdown style, syntax style, and palette colours or design tokens. Choose whether to activate the saved theme. | Huh fields, the shared Bubbles theme list, and the Lip Gloss canvas with Bubbles text input for colour values. See [theme and colour tests](../settings_test.go). |
| Layout and history | Set sidebar width, document width limit, starting pane, copy popup and remember-place. Preview widths in the sample reader. | Validated Huh fields, a Bubbles viewport for settings scroll, and the same reader layout used in normal browsing. See [settings tests](../settings_test.go) and [reader layouts](../layout_test.go). |
| Reader shortcuts | Capture one replacement key per action in settings. YAML accepts a list of keys for an action. | Bubbles key bindings with application-owned capture and save handling. See [config editor tests](../settings_test.go) and [key binding options](configuration.md#key-bindings). |
| Reader and overlays | Focus panes, toggle full-width reading, filter headings or themes, search the document, and select links or lint results. Accept a theme in the reader with `enter` to save it. Use `e` to edit document text in an external editor. | Bubble Tea routes input to Bubbles widgets and the document painter. See [reader interactions](../ui_test.go), [lint interactions](../lintui_test.go) and [editor handoff](../editor_test.go). |
| Settings preview controls | Toggle form and preview on short, narrow terminals, simulate colour depth, and cycle preview overlays during the session. | The config model sizes and styles an embedded reader. See [compact preview and resize tests](../settings_test.go). |

The first-live plan tracks pane reordering, draggable dividers, saved layout presets and contextual
settings under E2 and F1–F4. [First-live implementation plan](superpowers/plans/2026-11-27-first-live-reader.md)

The original design below records the beta7 audit. Two implementation choices preserve mcat’s
existing behaviour. Table panels use measured row rectangles for pointer input so clicks can
distinguish results from headers and details. Files and Contents share the row painter so hover,
keyboard focus and the open-file marker can each be represented. The reader retains its
source-aware painter for code blocks, Mermaid, search, links and text selection.

A short Linux/amd64 repeat of the existing view benchmark measured 2.16 ms and 519 allocations per
Links frame, compared with 9.01 ms and 4,633 allocations in the audit. This exercises repeated
drawing with the same selection. It does not measure time to navigate between results. Help
measured 4.57 ms and 841 allocations versus 3.81 ms and 1,129 before. These are single-run
figures on the same machine, with variable CPU load.

Regression tests cover filtered theme selection and rollback, link destination copying, background
search feedback, compact preview focus, field validation and settings geometry at 40×12, 80×24
and 120×40. Pseudo-terminal checks exercised MDX rendering and a 60×16 config session through
form, preview, back to form and quit.

## Original decision

Start with Links, Lint and Heading Jump. Give the three pickers one measured, clickable panel with a Bubbles table and a detail area for the selected row. Then reuse the panel for help, the theme list and configuration fields. The beta7 build already includes responsive link columns, tree guides, themed samples and config footer hints. Those are the starting point.

A smaller model (GPT-6 Luna) independently inventoried the user-facing surfaces. The component choices below were checked against the application and the installed sources for Lip Gloss 2.1.1, Bubbles 2.2.2, Bubble Tea 2.2.0 and Huh 2.0.3. This is a source and API audit with a baseline measurement; proposed integrations still need interaction tests.

## Evidence affecting the design

- The picker constructs a fresh Bubbles table and scans rows during rendering. Mouse handling independently reconstructs the row window and currently accepts clicks across the screen at the matching height. The theme chooser is a custom list of swatches, separate from those tables. See [tableBox, tableLines and themeBox](../look.go) and [overlayRow](../ui.go).
- Bubbles table exposes SetRows, SetColumns, SetCursor and Cursor. Its viewport and visible start offset are private, and its Update method handles key presses. Use an application-owned first-visible row and a cached table containing the visible slice. Resolve clicks from the same slice and panel rectangle. Guessing the widget’s private scroll offset would make selection fragile.
- Find already runs a background job. The status view checks the match count and query text before displaying “no matches”. Show a pending state for the current job, then display its results. See [search and findFinished](../ui.go) and [status](../look.go).
- The config editor sizes a real reader preview, stages changes and persists drafts. Embed Huh fields into this existing Bubble Tea program. Form.Init, Update and View, WithWidth, WithHeight and WithTheme support this arrangement. Key capture and save-to-disk remain application operations. See [config editor](../settings.go) and [draft handling](../draft.go).
- The current [layout matrix](../layout_test.go) passed all eight reader modes at five sizes from 40×12 through 200×50. One short Linux/amd64 run of [BenchmarkView](../perf_test.go) measured 1.56 ms and 437 allocations for plain reading, 2.04 ms and 737 for Find, 3.81 ms and 1,129 for Help, 9.01 ms and 4,633 for Links, and 2.65 ms and 1,008 for the theme picker. These measure complete frames. Profile before attributing the entire difference to tables or composition.

## Surface-by-surface decisions

| Surface and current owner | Component to adopt or extend | Application responsibility and visible improvement |
|---|---|---|
| Pane layout, breadcrumbs, headers and resize in ui.go and look.go | Bubble Tea WindowSizeMsg plus Lip Gloss Width, Height, JoinHorizontal and JoinVertical | Compute panel rectangles once for drawing and input. Preserve user sidebar/reading widths, filename visibility and selected pane through resize. |
| Files in tree.go and list.go | Migrate interaction to Bubbles tree.Model with Lip Gloss tree enumerators and indenters | Key nodes by relative path. Use NodeAtCurrentOffset, SetYOffset and ViewportYOffset for selection and pointer mapping. Keep directory discovery, reveal-on-link, collapsed folders and latest-file-wins async loading in mcat. |
| Contents and pagination in list.go | Extend the existing Bubbles List, row delegate and Paginator | Keep ordered heading IDs, preview on hover and keyboard movement, and the distinct reading-position mark. Use numeric page counts when dots would overflow. |
| Reader, wide mode, scrollbars, empty/loading/minimum-size states | Extend Bubbles Viewport, Spinner and Lip Gloss Place | The viewport already owns scrolling. Give it measured dimensions and use placement for empty states. Keep the visible-row painter for overlapping selections, links, matches and copy feedback. Evaluate gutters against the current coordinate tests. |
| Status, Find and context hints | Bubbles Textinput, Help, Key, Progress and Spinner; Bubble Tea job messages | Give the input remaining cells after the actual count is measured. Distinguish pending, zero and completed matches, including regex code search. Keep percentage-only mode in narrow layouts. |
| Links, Lint and Heading Jump | Shared Bubbles Table panel; Bubbles Textinput for heading filtering; Lip Gloss Wrap for selected details | Use stable result IDs. Cache rows and widths on data/profile/size changes. Show the selected destination or finding, reserve detail height while navigating, and route Enter and clicks through one activation path. Add copy destination using Bubble Tea SetClipboard. |
| Help and the files-used appendix in help.go | Bubbles Viewport around binding-derived Help sections; Lip Gloss Join for columns and table for file locations | Keep context-first ordering, rebound keys and resolved paths. Preserve the top section across resize and allow scrolling by wheel as well as key. |
| Reader and config theme choosers | One Bubbles List with swatch delegate, filtering and group tabs; existing Lip Gloss Blend1D sample | Preview by theme name from SelectedItem. Preserve Dark/Light/Custom, live preview, Enter and Esc rollback. Include empty filter and empty custom-group states. |
| Copy toast, dimmed backdrop, dialog frames and confirmations | Lip Gloss Border, Layer and Compositor; Huh Confirm for binary decisions | Start with the toast, then dialogs. Use Compositor.Hit for outer bounds, local rectangles for controls, and the existing copy-popup setting. Keep successful copy feedback available in the status line. |
| Config sections, long option lists, numbers, name and shortcuts | Bubbles viewport/list for scrolling; embedded Huh Select for choices, Input with validation for name and numeric edits; Bubbles Key for binding capture | Use stable setting IDs across basic/all-token views. Keep left/right stepping as a shortcut, use Enter for a searchable long option list, and stage an edited value until accepted. Show collisions and validation errors inline. |
| Save/discard, restore draft and missing themes | Reuse the existing Huh Confirm for two choices; use parent-handled Esc where a third outcome is needed | Share a themed prompt between viewer and config where applicable. Show which path or theme is affected; preserve existing shortcuts and the recovery draft on cancel. |
| HSL picker, hex input, recent swatches and contrast in colorpick.go | Bubbles Textinput for hex; Lip Gloss Canvas for the colour field and Style for a live text sample | There is no HSL slider in these pinned components. Keep HSL math, contrast calculation and cell-to-value mapping. Draw the selected cell and sample from the same calculated colour. Add copy hex; keep keyboard steps and Cancel rollback. |
| Live settings preview and colour-depth switch | Embed the existing reader model; use Lip Gloss Join and Bubble Tea size/profile messages | Split on wide screens and stack when both panels fit; on short screens offer a form/preview toggle. Isolate preview styles from the outer controls when migrating the package-wide styles variable. Keep simulated 16/256/truecolour output. |
| Markdown, MDX, plain text, lists, quotes, headings, inline links and emphasis | Wrap the existing Glamour output in the reader viewport; apply Lip Gloss styles from the current theme tokens | Goldmark/Glamour own parsing and typography. Preserve static MDX, large-file plain mode, heading anchors, lint source lines and OSC/escape sanitisation. |
| Document tables, syntax blocks and Mermaid | Prototype Lip Gloss table with Width, Wrap and StyleFunc for GFM tables; use Lip Gloss styles/borders around Chroma and Mermaid output | Compare per-column alignment, inline links, wrapping, CJK cell positions and exact copied source. Adopt the table backend once equivalence holds; preserve domain-specific rendering inside component frames. |
| CLI help, version and startup errors | Lip Gloss table or stacked sections for help; existing Lip Gloss writer for terminal-aware output | Keep version a single script-friendly line and diagnostics on stderr. Exercise redirects and NO_COLOR. |
| Editor/browser handoff, resume, clipboard, watch and notifications | Existing Bubble Tea ExecProcess, SetClipboard, FocusMsg and Tick; optional native indeterminate progress on slow foreground jobs | Keep reload, return focus, back history, draft persistence and external URL policy in mcat. Clear native progress when a job is superseded. |

## Delivery order

1. **Picker geometry and details.** Implement Links first; port Lint and Heading Jump after keyboard and mouse agree at every size. Test clicks in the margin, header and detail area, plus hover after page changes. Benchmark Links again.
2. **Reader feedback and Help.** Ship pending Find feedback and width-aware input, then move the help scroll window to a viewport. Reuse the panel bounds for help, transient notices and copy feedback.
3. **Navigation and theme lists.** Migrate Files to Bubbles Tree and the shared theme chooser to a filterable Bubbles List. Verify slow-load cancellation, link-driven file reveal, focus in Contents and theme rollback after filtering or resizing.
4. **Settings and customization.** Convert one long option field and one validated input before moving the remaining fields. Bind edits to working copies. Add the colour sample and compact preview toggle. Expose new actions through the existing keys system and consume existing palette tokens and layout preferences.
5. **Document and CLI presentation.** Compare the Lip Gloss table backend against the existing document fixtures, then update block frames and standalone help. Ship each adoption when its rendering and coordinate tests pass.

## Verification and handoff

For each slice, test the normal keyboard route, rebound keys, mouse, paste, Esc, focus restoration and resize with a selection active. Test small, middle and wide sizes in dark/light, monochrome and simulated low-colour modes. Extend the reader matrix to config modes and active overlays. Include long paths, duplicate heading titles, CJK, empty lists, a short terminal, multiple async searches and stale file loads. Use the existing document equivalence and interaction tests for every renderer change. Repeat view/scroll/resize benchmarks on the same machine and fixture; profile any material regression before migrating the next surface.

For source-changing slices, run tests and vet, advance the prerelease once, rebuild the root executable and verify its version as described in [AGENTS.md](../AGENTS.md). Documentation-only updates follow the separate rule in AGENTS.md.

## Reference inventory from the earlier audit

The migration decisions above supersede the earlier alternatives. The inventory below records alternatives considered.

This inventory covers the three skills named for the redesign. Bubbles v2.2.2 supplies 15 widgets, Lip Gloss v2.1.1 supplies the 17 groups of layout and rendering utilities below, and Bubble Tea v2.2.0 supplies the 17 runtime areas below. “Prototype” means the component overlaps custom behaviour that needs a side-by-side check.

### Bubbles widgets

| Component | Current implementation and candidate |
|---|---|
| Tree | Prototype replacing the Files pane’s flattened nodes and Bubbles list with a Bubbles tree. Use its Lip Gloss enumerator and indenter for branch guides, and map the selected node back to its file path. Retain async preview, parent navigation, link reveal and rebound keys. |
| List | Use a filtered list with a custom swatch delegate in the theme chooser. The chooser owns preview and rollback. Contents already uses a list and can keep its one-row-per-heading geometry. |
| Table | Give links, lint and heading jump persistent table models. Today tableLines constructs a widget for an already-windowed slice. Let one model own the cursor and scroll position, and derive pointer rows from it. |
| Viewport | Replace helpTop and the manual help window with a viewport. The reader already uses a viewport for scrolling. Its custom row renderer also handles document selection and link positions. |
| Paginator | Files and Contents already get page dots through list. Switch to a compact numeric page indicator when dots would crowd a narrow sidebar. |
| Help | Extend the reader’s binding-driven help to config and colour-picker footers. Give each editing mode its own short-help bindings. |
| Key | Replace duplicated literal key labels in settings hints with bindings shared by the handler and the help model. Preserve configuration shortcuts and the capture-a-key mode. |
| Textinput | Reuse the existing find, heading, theme-name and hex inputs. Add inline validation to hex/name editing and route paste and cursor messages to the active config input. |
| Cursor | Use one focused-field cursor treatment across those inputs. The existing virtual cursor travels with the rendered field through splits and overlays. |
| Progress | Extend the reading meter with a theme-derived blend; keep the numeric percentage on compact screens. |
| Spinner | Reuse the slow-render spinner for ongoing lint work. Start and stop it with the job and keep the previous document visible. |
| Filepicker | Optional Open dialog for another directory or document mid-session. Reuse mcat’s supported-file rules, binary checks and history. The workspace tree has a different role. |
| Stopwatch | The slow-render label already measures elapsed time. Adopt a stopwatch only if a job inspector needs pause, reset or several independently timed operations. |
| Timer | Consider a timer only for a visible countdown. Message expiry, debounce and hover prefetch each need a single deadline and already have one-shot commands. |
| Textarea | Optional scratch Markdown editor beside the existing live preview. This would be a new editing feature with draft and save semantics; keep it outside the styling pass. |

### Lip Gloss utilities

| Utility | Candidate |
|---|---|
| Style | Consolidate focus, hover, current-document and validation styles across list delegates, form fields and modal rows. |
| Color | Derive overlay surfaces and secondary labels from theme tokens. Use the editor’s contrast checks for text on derived colours. |
| Blending | Cache a Blend1D palette strip; try a Blend2D sample in the theme editor. The editable HSL plane should compute actual HSL values per cell. |
| Border | Replace repeated hand-built corners, padding and rules in boxed dialogs with a shared rounded frame. Preserve the title cut into its top edge. |
| Join | Compose the settings form and live preview as measured blocks on wide screens and stack them on narrow screens. |
| Position and whitespace | Use Place for empty documents, empty filter results and initial loading. Keep a compact, readable fallback below the minimum size. |
| Size | Use shared measured panel rectangles for display width, clipping and pointer offsets, especially with Unicode paths. |
| Wrap | Wrap long lint explanations, link destinations and config descriptions within a selected item’s detail area. Keep primary rows one cell line tall. |
| Ranges and runes | Prototype styling matched characters in plain picker labels. Compare coordinate units, overlapping highlights and embedded ANSI before touching the reader’s paint function. |
| Canvas | Prototype a cell-addressable colour sample or HSL panel. Pointer selection and the marker should reference the same cells. |
| Layer and compositor | Replace manual string splicing for the copy popup, then the backdrop and dialog. Use layer hit testing for panel bounds and widget-local offsets for rows. |
| Writer | Standalone CLI help already uses Lip Gloss output. Keep Bubble Tea in charge of interactive output and retain the config preview’s deliberately simulated colour depth. |
| Terminal query | Use the existing asynchronous background report in the running TUI. A standalone palette-preview command could query once if one is added. |
| compat | A migration utility for older colour APIs. The app already uses the native v2 colour path. |
| list renderer | Render static help examples, legends or a list of unsaved changes with custom bullets and indentation. |
| table renderer | Prototype the Markdown table backend using styled cells, alignment and selective rules. Check inline links, long code spans, CJK width and copy coordinates. |
| tree renderer | Render a static help example of nested folders, or supply enumerators to the interactive Bubbles tree. Avoid maintaining a second live selection model. |

### Bubble Tea runtime areas

| Area | Candidate |
|---|---|
| Program and model | Move picker-specific state and message handling into embedded models as each picker is converted. Keep one program per running screen. |
| Program options | Use fixed window sizes and colour profiles in visual tests. The available profiles make dark, light and low-colour comparisons repeatable when paired with background messages. |
| Declarative view and renderer | Add a document-aware window title. Use the root view for terminal-wide display settings and the model for widget layout. |
| Cursor | A hardware cursor is an optional alternative for an active text field. Translate its widget-relative coordinates after layout and handle a nil cursor. |
| Native progress bar | Mirror slow foreground rendering in the terminal’s indeterminate progress indicator. Clear it when the job ends or is superseded. |
| Commands and timers | Batch independent widget commands; keep generation IDs on debounced previews and delayed dismissals so late events cannot overwrite newer state. |
| Keyboard events | Route input to the active widget first where it owns the key, especially while filtering or capturing a binding. |
| Keyboard enhancements | Optional richer modifier capture in the keybinding editor. Offer enhanced combinations only when the terminal reports support. |
| Mouse events | Share layout rectangles between drawing and hit testing for tree branches, table rows, gradients and dialogs. Preserve Contents hover focus and document drag selection. |
| Paste and focus | Route paste to whichever editor field is active. Reuse focus reporting to dim inactive chrome and refresh the document when the terminal regains focus. |
| Clipboard | Selection and code already use SetClipboard. Extend it to the selected link destination and the current hex colour. |
| Colours and profile | Recompute colour ramps on profile, theme and size changes. Use glyph and weight distinctions in monochrome and basic colour modes. |
| Screen and window | Choose compact, split and wide-preview layouts from WindowSizeMsg. Retain the selected item and document position across transitions. |
| Subprocess execution | The editor and terminal-browser paths already use ExecProcess. Keep return and reload feedback consistent with other status messages. |
| Terminal queries and raw output | Reserve capability queries for an optional feature that actually needs them. The styling changes can use the existing Bubble Tea view and colour events. |
| Program status and resume | Optional terminal-integration work for foreground jobs in supporting terminals. Continue using mcat history for document position and config drafts for unsaved edits. |
| Logging and TTY | Use Bubble Tea tracing during focus, mouse and resize regression work. This is a development aid rather than a visible widget. |
