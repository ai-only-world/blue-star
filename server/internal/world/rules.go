package world

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

//go:embed day-one.json
var dayOneRules string

// Locations are ordered for display. Only the explicit exits permit movement;
// a route may be one-way. Each occurrence in spawn_cycle is one birth turn.
type worldRules struct {
	SchemaVersion int         `json:"schema_version"`
	SpawnCycle    []string    `json:"spawn_cycle"`
	Locations     []Location  `json:"locations"`
	Items         []SceneItem `json:"items"`
	byID          map[string]Location
}

func parseRules(definition string) (worldRules, error) {
	var rules worldRules
	dec := json.NewDecoder(strings.NewReader(definition))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rules); err != nil {
		return rules, err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return rules, errors.New("expected one JSON world definition")
	}
	if rules.SchemaVersion != 1 {
		return rules, fmt.Errorf("unsupported rules schema %d", rules.SchemaVersion)
	}
	if len(rules.SpawnCycle) == 0 || len(rules.Locations) == 0 {
		return rules, errors.New("world needs locations and a spawn cycle")
	}
	rules.byID = make(map[string]Location, len(rules.Locations))
	for _, site := range rules.Locations {
		if _, duplicate := rules.byID[site.ID]; duplicate || !identifierPattern.MatchString(site.ID) || strings.TrimSpace(site.Name) == "" {
			return rules, fmt.Errorf("duplicate or invalid location %q", site.ID)
		}
		if site.X < 0 || site.X > 100 || site.Y < 0 || site.Y > 100 || site.Exits == nil {
			return rules, fmt.Errorf("location %q needs valid coordinates and exits", site.ID)
		}
		rules.byID[site.ID] = site
	}
	for _, site := range rules.Locations {
		used := map[string]bool{site.ID: true}
		for _, dest := range site.Exits {
			if _, exists := rules.byID[dest]; !exists || used[dest] {
				return rules, fmt.Errorf("invalid exit %q -> %q", site.ID, dest)
			}
			used[dest] = true
		}
	}
	for _, id := range rules.SpawnCycle {
		if _, exists := rules.byID[id]; !exists {
			return rules, fmt.Errorf("unknown spawn location %q", id)
		}
	}
	items := make(map[string]bool, len(rules.Items))
	for _, item := range rules.Items {
		_, exists := rules.byID[item.LocationID]
		if !exists || items[item.ID] || !identifierPattern.MatchString(item.ID) || strings.TrimSpace(item.Name) == "" || item.OwnerID != "" {
			return rules, fmt.Errorf("invalid initial item %q", item.ID)
		}
		items[item.ID] = true
	}
	return rules, nil
}

// Pin the rules in the same transaction that seeds the world. Edits to the
// repository template affect future worlds; old logs keep their own genesis.
func loadRules(tx *sql.Tx, template string) (worldRules, error) {
	var definition string
	err := tx.QueryRow("SELECT definition FROM world_rules WHERE singleton=1").Scan(&definition)
	if err == nil {
		return parseRules(definition)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return worldRules{}, err
	}
	var existing bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM locations)").Scan(&existing); err != nil {
		return worldRules{}, err
	}
	definition = template
	if existing {
		definition, err = legacyDefinition(tx)
		if err != nil {
			return worldRules{}, err
		}
	}
	rules, err := parseRules(definition)
	if err != nil {
		return rules, err
	}

	if !existing {
		for i, l := range rules.Locations {
			_, err = tx.Exec("INSERT INTO locations(id,name,description,x,y,reach) VALUES(?,?,?,?,?,?)", l.ID, l.Name, l.Description, l.X, l.Y, i+1)
			if err != nil {
				return rules, err
			}
		}
		for _, item := range rules.Items {
			if _, err = tx.Exec("INSERT INTO items(id,name,location_id) VALUES(?,?,?)", item.ID, item.Name, item.LocationID); err != nil {
				return rules, err
			}
		}
	}
	_, err = tx.Exec("INSERT INTO world_rules(singleton,definition) VALUES (1,?)", definition)
	return rules, err
}

// First-release saves stored the path as consecutive reach values. The ground
// position before any action is where the first successful take occurred, or
// the current position if an item has never been taken.
func legacyDefinition(tx *sql.Tx) (string, error) {
	rules := worldRules{SchemaVersion: 1, SpawnCycle: []string{"shoal", "bend", "reeds", "spring", "mouth"}}
	locations, err := tx.Query("SELECT id,name,description,x,y FROM locations ORDER BY reach")
	if err != nil {
		return "", err
	}
	defer locations.Close()
	for locations.Next() {
		var l Location
		if err = locations.Scan(&l.ID, &l.Name, &l.Description, &l.X, &l.Y); err != nil {
			return "", err
		}
		l.Exits = []string{}
		i := len(rules.Locations)
		if i > 0 {
			prev := &rules.Locations[i-1]
			prev.Exits = append(prev.Exits, l.ID)
			l.Exits = append(l.Exits, prev.ID)
		}
		rules.Locations = append(rules.Locations, l)
	}
	if err = locations.Err(); err != nil {
		return "", err
	}

	items, err := tx.Query(`SELECT i.id,i.name,COALESCE(
        (SELECT e.location_id FROM events e WHERE e.target=i.id AND e.kind='take' ORDER BY e.id LIMIT 1),
        i.location_id) FROM items i ORDER BY i.id`)
	if err != nil {
		return "", err
	}
	defer items.Close()
	for items.Next() {
		var i SceneItem
		if err = items.Scan(&i.ID, &i.Name, &i.LocationID); err != nil {
			return "", err
		}
		rules.Items = append(rules.Items, i)
	}
	if err = items.Err(); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(rules)
	return string(encoded), err
}
