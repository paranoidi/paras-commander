package keymap

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/paranoidi/paras-commander/internal/config"
)

// LoadFromPaths resolves the full Bundle (global + view + dialog overlays) using a layered merge per table:
//
//  1. built-in defaults (DefaultActionKeys / DefaultJobsOverlayKeys / DefaultCommandsOverlayKeys /
//     DefaultMessagesOverlayKeys / DefaultFilePreviewOverlayKeys / DefaultDialogInputOverlayKeys / DefaultRenameDialogOverlayKeys /
//     DefaultMkdirDialogOverlayKeys / DefaultBookmarkDialogOverlayKeys / DefaultFindDialogOverlayKeys / DefaultHistoryDialogOverlayKeys /
//     DefaultFlattenDialogOverlayKeys / DefaultTransferDialogOverlayKeys)
//  2. keybindings.toml's matching tables (when present)
//
// keybindings.toml can be absent without failing startup; built-in defaults
// remain wherever no overrides are supplied. Layering applies independently
// per table so a user can override only the global map, only one overlay,
// or any combination.
func LoadFromPaths(paths config.Paths) (*Bundle, error) {
	globalLayer := DefaultActionKeys()
	overlayLayers := defaultOverlayLayers()
	menuLayers := defaultLetterMenuKeys()

	file := strings.TrimSpace(paths.KeybindingsFile)
	if file == "" && strings.TrimSpace(paths.ConfigDir) != "" {
		file = filepath.Join(paths.ConfigDir, "keybindings.toml")
	}
	if file == "" {
		return buildBundle(globalLayer, overlayLayers, menuLayers)
	}

	raw, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return buildBundle(globalLayer, overlayLayers, menuLayers)
		}
		return nil, fmt.Errorf("read keybindings %q: %w", file, err)
	}

	mainUser, overlayUser, menuUser, err := parseKeybindingsFile(raw, file)
	if err != nil {
		return nil, err
	}
	globalLayer = mergeBindings(globalLayer, mainUser)
	for i, userKeys := range overlayUser {
		overlayLayers[i] = mergeBindings(overlayLayers[i], userKeys)
	}
	for table, user := range menuUser {
		menuLayers[table] = mergeMenuKeys(menuLayers[table], user)
	}
	return buildBundle(globalLayer, overlayLayers, menuLayers)
}

// DefaultBundle returns built-in global + overlay defaults (no keybindings file).
func DefaultBundle() (*Bundle, error) {
	return buildBundle(DefaultActionKeys(), defaultOverlayLayers(), defaultLetterMenuKeys())
}

// buildBundle builds the maps from global, the overlay layers and menus (letter-menu keys by
// table name, see letterMenus).
func buildBundle(global map[string][]string, overlayLayers []map[string][]string, menus map[string]map[string]string) (*Bundle, error) {
	for _, m := range letterMenus {
		if err := m.validate(menus[m.table]); err != nil {
			return nil, err
		}
	}
	gMap, err := Build(global)
	if err != nil {
		return nil, err
	}
	overlayMaps := make([]*Map, len(overlayLayers))
	for i, layer := range overlayLayers {
		m, err := Build(layer)
		if err != nil {
			return nil, err
		}
		overlayMaps[i] = m
	}
	if len(overlayMaps) != len(overlayRegistry) {
		return nil, fmt.Errorf("keymap: overlay map count %d != registry %d", len(overlayMaps), len(overlayRegistry))
	}
	return &Bundle{
		Global:              gMap,
		Jobs:                overlayMaps[0],
		Commands:            overlayMaps[1],
		Messages:            overlayMaps[2],
		FilePreview:         overlayMaps[3],
		DialogInput:         overlayMaps[4],
		RenameDialog:        overlayMaps[5],
		MkdirDialog:         overlayMaps[6],
		BookmarkDialog:      overlayMaps[7],
		FindDialog:          overlayMaps[8],
		HistoryDialog:       overlayMaps[9],
		FlattenDialog:       overlayMaps[10],
		TransferDialog:      overlayMaps[11],
		Compare:             overlayMaps[12],
		Dedup:               overlayMaps[13],
		Terminal:            overlayMaps[14],
		MassRenameDialog:    overlayMaps[15],
		RunForEachDialog:    overlayMaps[16],
		PinDialog:           overlayMaps[17],
		HelpDialog:          overlayMaps[18],
		UserMenu:            overlayMaps[19],
		CommandOutputDialog: overlayMaps[20],
		ColumnsDialog:       overlayMaps[21],
		FilePreviewSearch:   overlayMaps[22],
		Unique:              overlayMaps[23],
		ThemeDialog:         overlayMaps[24],
		PatternDialog:       overlayMaps[25],
		JumpDialog:          overlayMaps[26],
		ConfigDialog:        overlayMaps[27],
		SelectedStrip:       overlayMaps[28],
		Copies:              overlayMaps[29],
		CompareSelect:       overlayMaps[30],
		LeaderKey:           menus[LeaderKeyShortcutsTable],
		CopyMenuKey:         menus[CopyMenuShortcutsTable],
		PreviewMenuKey:      menus[PreviewMenuShortcutsTable],
		FileIndexMenuKey:    menus[FileIndexMenuShortcutsTable],
	}, nil
}

// parseKeybindingsFile reads the [main] keys, the overlay keys (overlayRegistry order) and the
// letter-menu keys by table name.
func parseKeybindingsFile(raw []byte, label string) (mainKeys map[string][]string, overlayKeys []map[string][]string, menuKeys map[string]map[string]string, err error) {
	var top map[string]interface{}
	if err := toml.Unmarshal(raw, &top); err != nil {
		return nil, nil, nil, fmt.Errorf("parse keybindings %q: %w", label, err)
	}
	if len(top) == 0 {
		emptyOverlays := make([]map[string][]string, len(overlayRegistry))
		for i := range emptyOverlays {
			emptyOverlays[i] = map[string][]string{}
		}
		return map[string][]string{}, emptyOverlays, map[string]map[string]string{}, nil
	}
	if err := validateKeybindingsTopLevel(top, label); err != nil {
		return nil, nil, nil, err
	}

	mainKeys = map[string][]string{}
	if rawMain, ok := top[MainShortcutsTable]; ok {
		table, ok := rawMain.(map[string]interface{})
		if !ok {
			return nil, nil, nil, fmt.Errorf("parse keybindings %q: [main] must be a table", label)
		}
		if err := collectActionKeys(table, "", mainKeys); err != nil {
			return nil, nil, nil, fmt.Errorf("parse keybindings %q: %w", label, err)
		}
		for action, keys := range mainKeys {
			if len(keys) == 0 {
				return nil, nil, nil, fmt.Errorf("parse keybindings %q: action %q has empty key list", label, action)
			}
		}
	}

	menuKeys = make(map[string]map[string]string, len(letterMenus))
	for _, m := range letterMenus {
		menuKeys[m.table] = map[string]string{}
		raw, ok := top[m.table]
		if !ok {
			continue
		}
		table, ok := raw.(map[string]interface{})
		if !ok {
			return nil, nil, nil, fmt.Errorf("parse keybindings %q: [%s] must be a table", label, m.table)
		}
		if err := collectMenuLetterKeys(table, "", menuKeys[m.table], label, m.table); err != nil {
			return nil, nil, nil, err
		}
	}

	overlayKeys = make([]map[string][]string, len(overlayRegistry))
	for i, spec := range overlayRegistry {
		overlayKeys[i] = map[string][]string{}
		rawTable, ok := resolveShortcutTableNode(top, spec.TableName)
		if !ok {
			continue
		}
		if err := collectActionKeys(rawTable, "", overlayKeys[i]); err != nil {
			return nil, nil, nil, fmt.Errorf("parse keybindings %q: %w", label, err)
		}
		if err := validateOverlayKeysFromFile(overlayKeys[i], label, spec); err != nil {
			return nil, nil, nil, err
		}
	}

	return mainKeys, overlayKeys, menuKeys, nil
}

func validateKeybindingsTopLevel(top map[string]interface{}, label string) error {
	for k, v := range top {
		if isLetterMenuTable(k) {
			if _, ok := v.(map[string]interface{}); !ok {
				return fmt.Errorf("parse keybindings %q: [%s] must be a table", label, k)
			}
			continue
		}
		switch k {
		case MainShortcutsTable, JobsShortcutsTable, CommandsShortcutsTable, MessagesShortcutsTable, FilePreviewShortcutsTable, FilePreviewSearchShortcutsTable, CompareShortcutsTable, DedupShortcutsTable, UniqueShortcutsTable, CopiesShortcutsTable, SelectedStripShortcutsTable, TerminalShortcutsTable:
			if _, ok := v.(map[string]interface{}); !ok {
				return fmt.Errorf("parse keybindings %q: [%s] must be a table", label, k)
			}
		case DialogShortcutsGroup:
			dialogTable, ok := v.(map[string]interface{})
			if !ok {
				return fmt.Errorf("parse keybindings %q: [dialog] must be a table", label)
			}
			for sub, subVal := range dialogTable {
				if !IsDialogShortcutSubtable(sub) {
					return fmt.Errorf("parse keybindings %q: unknown [dialog.%s] sub-table", label, sub)
				}
				if _, ok := subVal.(map[string]interface{}); !ok {
					return fmt.Errorf("parse keybindings %q: [dialog.%s] must be a table", label, sub)
				}
			}
		default:
			return fmt.Errorf("parse keybindings %q: unknown field %q (allowed: main, leader_key, copy_menu, preview_menu, fileindex_menu, jobs, commands, messages, preview, preview_search, compare, dedup, unique, selected, terminal, dialog)", label, k)
		}
	}
	return nil
}

func collectActionKeys(node map[string]interface{}, prefix string, out map[string][]string) error {
	for k, v := range node {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch vv := v.(type) {
		case map[string]interface{}:
			if err := collectActionKeys(vv, full, out); err != nil {
				return err
			}
		case []interface{}:
			strs := make([]string, 0, len(vv))
			for _, item := range vv {
				s, ok := item.(string)
				if !ok {
					return fmt.Errorf("key %q: expected string list elements", full)
				}
				strs = append(strs, s)
			}
			out[full] = strs
		default:
			return fmt.Errorf("key %q: unsupported type %T", full, v)
		}
	}
	return nil
}

func collectMenuLetterKeys(node map[string]interface{}, prefix string, out map[string]string, label, table string) error {
	for k, v := range node {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch vv := v.(type) {
		case map[string]interface{}:
			if err := collectMenuLetterKeys(vv, full, out, label, table); err != nil {
				return err
			}
		case string:
			out[full] = vv
		default:
			return fmt.Errorf("parse keybindings %q: %s key %q: expected string", label, table, full)
		}
	}
	return nil
}

// mergeBindings overlays user keys on defaults: for each action present in user, replace default chords entirely.
func mergeBindings(defaults, user map[string][]string) map[string][]string {
	out := make(map[string][]string)
	for k, v := range defaults {
		out[k] = append([]string(nil), v...)
	}
	for action, keys := range user {
		out[action] = append([]string(nil), keys...)
	}
	return out
}

// WriteDefaultStub writes default keybindings TOML to path.
func WriteDefaultStub(filename string) error {
	if filename == "" {
		return fmt.Errorf("keybindings stub filename is required")
	}
	var buf bytes.Buffer
	if err := EncodeDefaultStub(&buf); err != nil {
		return err
	}
	if err := os.WriteFile(filename, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write keybindings stub %q: %w", filename, err)
	}
	return nil
}

type dialogShortcuts struct {
	Input         map[string][]string `toml:"input"`
	Rename        map[string][]string `toml:"rename"`
	MassRename    map[string][]string `toml:"mass_rename"`
	Mkdir         map[string][]string `toml:"mkdir"`
	Bookmark      map[string][]string `toml:"bookmark"`
	Find          map[string][]string `toml:"find"`
	Jump          map[string][]string `toml:"jump"`
	History       map[string][]string `toml:"history"`
	Flatten       map[string][]string `toml:"flatten"`
	Transfer      map[string][]string `toml:"transfer"`
	RunForEach    map[string][]string `toml:"run_for_each"`
	Pin           map[string][]string `toml:"pin"`
	Help          map[string][]string `toml:"help"`
	UserMenu      map[string][]string `toml:"user_menu"`
	CommandOutput map[string][]string `toml:"command_output"`
	Columns       map[string][]string `toml:"columns"`
	Theme         map[string][]string `toml:"theme"`
	Pattern       map[string][]string `toml:"pattern"`
	Config        map[string][]string `toml:"config"`
	CompareSelect map[string][]string `toml:"compare_select"`
}

// EncodeDefaultStub writes the canonical keybindings TOML: a leading
// comment block describing the file and then shortcut tables as
// real (uncommented) entries.
//
// The output is sourced from DefaultActionKeys (includes jobs.open and commands.open via
// specs) and overlay defaults. Adding a new ActionSpec default chord or extending an overlay map is
// automatically reflected in every stub written via `--config-stub`
// without further plumbing.
func EncodeDefaultStub(w io.Writer) error {
	header := "# Global shortcuts under [main]. Each value is a list of\n" +
		"# chord strings (single-stroke). See docs/keybindings.md for syntax.\n" +
		"#\n" +
		"# View overlays ([jobs], [commands], [messages], [preview], [terminal]) take precedence over\n" +
		"# [main] while that view is focused.\n" +
		"# Dialog overlays ([dialog.input], [dialog.rename], …) apply only while\n" +
		"# the matching dialog context is focused.\n" +
		"#\n" +
		"# Fuzzy path picker on copy/move destination or symlink/hardlink path rows\n" +
		"# uses the same chords as bookmark.open under [main].\n" +
		"#\n" +
		overlayStubHeaderComments() +
		"#\n" +
		"# [leader_key] — Esc function-menu keys (case-sensitive: f and F may differ; ?, comma, period, < and \" allowed; empty omits).\n" +
		"# [copy_menu] — `\"` copy-menu keys (letters only; empty omits).\n" +
		"# [preview_menu] — `:` fullscreen-preview-menu keys (letters only; empty omits;\n" +
		"# applies only while the F3 fullscreen preview is focused).\n" +
		"# [fileindex_menu] — fileindex-menu keys (letters only; empty omits).\n\n"
	if _, err := io.WriteString(w, header); err != nil {
		return fmt.Errorf("encode keybindings stub header: %w", err)
	}
	payload := struct {
		Main          map[string][]string `toml:"main"`
		LeaderKey     map[string]string   `toml:"leader_key"`
		CopyMenu      map[string]string   `toml:"copy_menu"`
		PreviewMenu   map[string]string   `toml:"preview_menu"`
		FileIndex     map[string]string   `toml:"fileindex_menu"`
		Jobs          map[string][]string `toml:"jobs"`
		Commands      map[string][]string `toml:"commands"`
		Messages      map[string][]string `toml:"messages"`
		FilePreview   map[string][]string `toml:"preview"`
		PreviewSearch map[string][]string `toml:"preview_search"`
		Compare       map[string][]string `toml:"compare"`
		Dedup         map[string][]string `toml:"dedup"`
		Unique        map[string][]string `toml:"unique"`
		Copies        map[string][]string `toml:"copies"`
		Selected      map[string][]string `toml:"selected"`
		Terminal      map[string][]string `toml:"terminal"`
		Dialog        dialogShortcuts     `toml:"dialog"`
	}{
		Main:          DefaultActionKeys(),
		LeaderKey:     DefaultLeaderKeys(),
		CopyMenu:      DefaultCopyMenuKeys(),
		PreviewMenu:   DefaultPreviewMenuKeys(),
		FileIndex:     DefaultFileIndexMenuKeys(),
		Jobs:          DefaultJobsOverlayKeys(),
		Commands:      DefaultCommandsOverlayKeys(),
		Messages:      DefaultMessagesOverlayKeys(),
		FilePreview:   DefaultFilePreviewOverlayKeys(),
		PreviewSearch: DefaultFilePreviewSearchOverlayKeys(),
		Compare:       DefaultCompareOverlayKeys(),
		Dedup:         DefaultDedupOverlayKeys(),
		Unique:        DefaultUniqueOverlayKeys(),
		Copies:        DefaultCopiesOverlayKeys(),
		Selected:      DefaultSelectedStripOverlayKeys(),
		Terminal:      DefaultTerminalOverlayKeys(),
		Dialog: dialogShortcuts{
			Input:         DefaultDialogInputOverlayKeys(),
			Rename:        DefaultRenameDialogOverlayKeys(),
			MassRename:    DefaultMassRenameDialogOverlayKeys(),
			Mkdir:         DefaultMkdirDialogOverlayKeys(),
			Bookmark:      DefaultBookmarkDialogOverlayKeys(),
			Find:          DefaultFindDialogOverlayKeys(),
			Jump:          DefaultJumpDialogOverlayKeys(),
			History:       DefaultHistoryDialogOverlayKeys(),
			Flatten:       DefaultFlattenDialogOverlayKeys(),
			Transfer:      DefaultTransferDialogOverlayKeys(),
			RunForEach:    DefaultRunForEachDialogOverlayKeys(),
			Pin:           DefaultPinDialogOverlayKeys(),
			Help:          DefaultHelpDialogOverlayKeys(),
			UserMenu:      DefaultUserMenuOverlayKeys(),
			CommandOutput: DefaultCommandOutputDialogOverlayKeys(),
			Columns:       DefaultColumnsDialogOverlayKeys(),
			Theme:         DefaultThemeDialogOverlayKeys(),
			Pattern:       DefaultPatternDialogOverlayKeys(),
			Config:        DefaultConfigDialogOverlayKeys(),
			CompareSelect: DefaultCompareSelectDialogOverlayKeys(),
		},
	}
	if err := toml.NewEncoder(w).Encode(payload); err != nil {
		return fmt.Errorf("encode keybindings stub: %w", err)
	}
	return nil
}
