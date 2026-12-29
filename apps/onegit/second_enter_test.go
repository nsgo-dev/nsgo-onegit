package main

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-onegit/apps/onegit/internal/customcmd"
)

// A second Enter on a removal button must not reach the row that takes the
// removed one's place.
func TestSecondEnterRemovesOneCustomCommandInput(t *testing.T) {
	dir := tempDir(t)
	s := &settings{
		path:           filepath.Join(dir, "config.yaml"),
		customCmdPath:  filepath.Join(dir, "custom_commands.yaml"),
		systemLanguage: "en-US",
		customCmds: []customcmd.Command{
			{ID: "a", Name: "Same", Action: customcmd.ActionShell, Target: customcmd.TargetRepository, Script: "true",
				Inputs: []customcmd.InputField{{Name: "x", Default: "1"}, {Name: "x", Default: "2"}, {Name: "x", Default: "3"}}},
		},
	}
	app := show(t, s, s.toolbar)
	s.show("custom-commands", "")
	app.Settle()

	// The inputs share a name, so only the draft tells them apart.
	app.Press("id:customcmd-edit-a")
	app.Focus("id:customcmd-input-remove-0")
	app.Key("Enter")
	app.Key("Enter")
	if in := s.customCmdEditor.inputs; len(in) != 2 || in[0].def != "2" || in[1].def != "3" {
		t.Fatalf("inputs after two Enters = %+v, want the first gone", in)
	}
	// An added input takes no removed one's identity, and the rows left still edit their own.
	app.Press("id:customcmd-add-input")
	app.Type("id:customcmd-input-name-3", "added")
	app.Type("id:customcmd-input-label-1", "second")
	if in := s.customCmdEditor.inputs; len(in) != 3 || in[2].name != "added" || in[0].label != "second" {
		t.Fatalf("inputs after an edit = %+v", in)
	}
}
