package world

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRulesPinnedOnCreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.db")
	// Create a tiny world with a one-way trail that skips the middle site.
	template := `{
      "schema_version":1,"spawn_cycle":["hill","ford"],
      "locations":[
        {"id":"hill","name":"Hill","exits":["ford"]},
        {"id":"marsh","name":"Marsh","exits":[]},
        {"id":"ford","name":"Ford","exits":["marsh"]}
      ],
      "items":[{"id":"reed","name":"Reed","location_id":"ford"}]
    }`
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(genesis); err != nil {
		t.Fatal(err)
	}
	if _, err = loadRules(tx, template); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	// Open uses the standard Day One template; an existing save must ignore it.
	s := openWorld(t, path)
	defer s.Close()
	a := join(t, s, alder, "A")
	b := join(t, s, birch, "B")
	if a.LocationID != "hill" || b.LocationID != "ford" {
		t.Fatalf("spawn cycle: %+v %+v", a, b)
	}
	if exits := observe(t, s, alder, 0).Location.Exits; !reflect.DeepEqual(exits, []string{"ford"}) {
		t.Fatalf("observed exits: %v", exits)
	}
	act(t, s, alder, Action{RequestID: "down", Type: "move", Target: "ford"})
	_, err = s.Act(context.Background(), alder, Action{RequestID: "up", Type: "move", Target: "hill"})
	wantErrorCode(t, err, "conflict")
	items := observe(t, s, alder, 0).Items
	if len(items) != 1 || items[0].ID != "reed" {
		t.Fatalf("initial items: %v", items)
	}
}

func TestUpgradeUsesOriginalItemPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.db")
	s := openWorld(t, path)
	a := join(t, s, alder, "A")
	first := observe(t, s, alder, 0).Items[0]
	act(t, s, alder, Action{RequestID: "pick", Type: "take", Target: first.ID})
	act(t, s, alder, Action{RequestID: "move", Type: "move", Target: "bend"})
	act(t, s, alder, Action{RequestID: "drop", Type: "drop", Target: first.ID})
	if _, err := s.writer.Exec("DROP TABLE world_rules"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	imported := openWorld(t, path)
	defer imported.Close()
	pos := ""
	for _, item := range imported.rules.Items {
		if item.ID == first.ID {
			pos = item.LocationID
		}
	}
	if pos != a.LocationID {
		t.Fatalf("item genesis shifted to %q; want %q", pos, a.LocationID)
	}
	current := observe(t, imported, alder, 0)
	if current.Self.LocationID != "bend" {
		t.Fatal("migration moved resident")
	}
	present := false
	for _, item := range current.Items {
		if item.ID == first.ID {
			present = true
		}
	}
	if !present {
		t.Fatal("migration moved item")
	}
}

func TestUnknownRuleExitRejected(t *testing.T) {
	_, err := parseRules(`{"schema_version":1,"spawn_cycle":["hill"],"locations":[{"id":"hill","name":"Hill","exits":["missing"]}],"items":[]}`)
	if err == nil {
		t.Fatal("unknown exit accepted")
	}
}
