package keys

import (
	"slices"
	"testing"
)

// Rebind swaps an action's keys and keeps its description; unknown or empty entries are warnings.
func TestRebind(t *testing.T) {
	k := DefaultKeyMap()
	desc := k.Global.Find.Help().Desc
	w := k.Rebind(map[string][]string{"find": {"ctrl+f"}, "nope": {"x"}, "quit": nil})
	if len(w) != 2 {
		t.Errorf("warnings %q, want two", w)
	}
	if !slices.Equal(k.Global.Find.Keys(), []string{"ctrl+f"}) || k.Global.Find.Help().Desc != desc {
		t.Errorf("find is %v %q", k.Global.Find.Keys(), k.Global.Find.Help().Desc)
	}
	if len(k.Global.Quit.Keys()) == 0 {
		t.Error("an empty rebind should keep the old keys")
	}
}
