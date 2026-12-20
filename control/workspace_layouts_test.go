package main

import (
	"testing"

	"control/internal/db"
)

func TestValidateWorkspaceGrid(t *testing.T) {
	cases := []struct {
		name string
		grid workspaceGrid
		ok   bool
	}{
		{"default", defaultWorkspaceLayout.Layout, true},
		{"empty", workspaceGrid{}, true},
		{"unknown panel", workspaceGrid{Items: []workspaceItem{{Panel: "nope", W: 1, H: 1}}}, false},
		{"duplicate", workspaceGrid{Items: []workspaceItem{
			{Panel: "chat", X: 0, W: 1, H: 1}, {Panel: "chat", X: 1, W: 1, H: 1},
		}}, false},
		{"overflows", workspaceGrid{Items: []workspaceItem{{Panel: "chat", X: 12, W: 13, H: 1}}}, false},
		{"zero size", workspaceGrid{Items: []workspaceItem{{Panel: "chat", W: 0, H: 1}}}, false},
		{"overlap", workspaceGrid{Items: []workspaceItem{
			{Panel: "chat", X: 0, Y: 0, W: 6, H: 6}, {Panel: "files", X: 5, Y: 5, W: 2, H: 2},
		}}, false},
		{"touching", workspaceGrid{Items: []workspaceItem{
			{Panel: "chat", X: 0, Y: 0, W: 6, H: 6}, {Panel: "files", X: 6, Y: 0, W: 6, H: 6},
		}}, true},
	}
	for _, tc := range cases {
		if err := validateWorkspaceGrid(tc.grid); (err == nil) != tc.ok {
			t.Errorf("%s: got %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

func TestWorkspaceLayoutMergesFilePanels(t *testing.T) {
	raw := []byte(`{"items":[
		{"panel":"chat","x":0,"y":0,"w":12,"h":24},
		{"panel":"transfer","x":12,"y":0,"w":12,"h":4},
		{"panel":"diff","x":12,"y":4,"w":12,"h":20}
	]}`)
	got := toWorkspaceLayoutDTO(db.WorkspaceLayout{Layout: raw}).Layout.Items
	want := []workspaceItem{
		{Panel: "chat", X: 0, Y: 0, W: 12, H: 24},
		{Panel: "files", X: 12, Y: 4, W: 12, H: 20},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if err := validateWorkspaceGrid(workspaceGrid{Items: got}); err != nil {
		t.Errorf("merged layout does not validate: %v", err)
	}
}
