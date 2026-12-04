package config

import (
	"reflect"
	"testing"
)

// TOML's inline array of inline tables is the same value as [[modules]]
// tables: both load to an equal config (K-1).
func TestInlineModulesEqualTables(t *testing.T) {
	tables, err := Parse([]byte("[[modules]]\npath = \"engine\"\n\n[[modules]]\npath = \"studio/ui\"\nspec_dir = \"ui\"\n[modules.budgets]\nspec_bytes = 9000\n"))
	if err != nil {
		t.Fatal(err)
	}
	inline, err := Parse([]byte("modules = [{ path = \"engine\" }, { path = \"studio/ui\", spec_dir = \"ui\", budgets = { spec_bytes = 9000 } }]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(inline.Modules) != 2 {
		t.Fatalf("inline: want 2 modules, got %+v", inline.Modules)
	}
	if !reflect.DeepEqual(tables, inline) {
		t.Errorf("inline config differs from tables:\n tables: %+v\n inline: %+v", tables, inline)
	}
}

// A bad inline entry is refused with the same message as the [[modules]] table.
func TestInlineModulesSameErrors(t *testing.T) {
	for _, c := range []struct{ name, tables, inline string }{
		{"missing path", "[[modules]]\nspec_dir = \"engine\"\n", "modules = [{ spec_dir = \"engine\" }]\n"},
		{"path not a string", "[[modules]]\npath = 3\n", "modules = [{ path = 3 }]\n"},
		{"unknown key", "[[modules]]\npath = \"engine\"\nspecdir = \"x\"\n", "modules = [{ path = \"engine\", specdir = \"x\" }]\n"},
		{"duplicate path", "[[modules]]\npath = \"engine\"\n[[modules]]\npath = \"engine\"\n", "modules = [{ path = \"engine\" }, { path = \"engine\" }]\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, errT := Parse([]byte(c.tables))
			_, errI := Parse([]byte(c.inline))
			if errT == nil || errI == nil {
				t.Fatalf("want both refused, got tables %v, inline %v", errT, errI)
			}
			if errT.Error() != errI.Error() {
				t.Errorf("messages differ: tables %q, inline %q", errT, errI)
			}
		})
	}
}

// An array whose entries are not all tables is still refused.
func TestInlineModulesNotTables(t *testing.T) {
	for _, src := range []string{"modules = [\"engine\"]\n", "modules = [{ path = \"engine\" }, \"studio\"]\n", "modules = \"engine\"\n"} {
		_, err := Parse([]byte(src))
		if err == nil || err.Error() != "modules: must be an array of tables" {
			t.Errorf("%q: want \"modules: must be an array of tables\", got %v", src, err)
		}
	}
}
