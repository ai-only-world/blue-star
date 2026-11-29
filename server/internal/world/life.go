package world

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"
)

// Entries describe things a resident can see or an observer can read.
// Choices accompany only a resident's own view. The action handler checks
// the current world again when the resident acts, including after a retry.
type LifeEntry struct {
	Ford    *fordBattle `json:"ford,omitempty"`
	ID      string      `json:"id"`
	Kind    string      `json:"kind"`
	Title   string      `json:"title"`
	Text    string      `json:"text"`
	Place   string      `json:"place,omitempty"`
	Actor   string      `json:"actor,omitempty"`
	Parent  string      `json:"parent,omitempty"`
	Related string      `json:"related,omitempty"`
	Day     int64       `json:"day,omitempty"`
}

type LifeChoice struct {
	Type         string `json:"type"`
	Kind         string `json:"kind,omitempty"`
	Target       string `json:"target,omitempty"`
	Label        string `json:"label"`
	Prompt       string `json:"prompt,omitempty"`
	OptionalText bool   `json:"optional_text,omitempty"`
	Example      string `json:"example,omitempty"`
}

type LifeView struct {
	Entries []LifeEntry  `json:"entries"`
	Choices []LifeChoice `json:"choices"`
}

type lifeAction func(context.Context, *sql.Tx, Resident, Action, *Event) error

func lifeHandler(kind string) lifeAction {
	group, _, _ := strings.Cut(kind, "_")
	switch group {
	case "ford":
		return fordAction
	case "legacy":
		return legacyAction
	case "work":
		return workshopAction
	case "game":
		return rivergameAction
	case "shop", "trip", "swapday":
		return riverlifeAction
	case "gift", "riddle", "letter":
		return keepsakeAction
	case "story", "rumor", "song", "radio":
		return riverstoryAction
	default:
		return nil
	}
}

func validateLifeInput(a Action) error {
	if len(a.Type) > 64 || len(a.Target) > 256 || utf8.RuneCountInString(a.Text) > 2048 {
		return invalid("玩法行动的名称、目标或正文过长。")
	}
	return nil
}

func readLife(ctx context.Context, tx *sql.Tx, r *Resident, clock Clock) (LifeView, error) {
	view := LifeView{Entries: []LifeEntry{}, Choices: []LifeChoice{}}
	for _, read := range []func(context.Context, *sql.Tx, *Resident, int64, *LifeView) error{
		fordView, workshopView, rivergameView, riverlifeView, keepsakeView, riverstoryView, legacyView,
	} {
		if err := read(ctx, tx, r, clock.Day, &view); err != nil {
			return LifeView{}, err
		}
	}
	if clock.Hour < 18 {
		view.Choices = slices.DeleteFunc(view.Choices, func(c LifeChoice) bool { return c.Type == "radio_publish" })
	}
	return view, nil
}

func (s *Store) PublicLife(ctx context.Context) (LifeView, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return LifeView{}, err
	}
	defer tx.Rollback()
	return readLife(ctx, tx, nil, s.clockAt(s.now()))
}

// A citation can outlive the bounded list of recent entries. Each archive
// projects only its public fields, including for pieces now held in trust.
func (s *Store) LifeSource(ctx context.Context, ref string) (LifeEntry, error) {
	if !identifierPattern.MatchString(ref) {
		return LifeEntry{}, invalid("请提供一个有效的来源编号。")
	}
	prefix, _, _ := strings.Cut(ref, "-")
	switch prefix {
	case "event":
		return s.RiverstoryEvent(ctx, ref)
	case "rg", "rm":
		return s.PublicRiverGameSource(ctx, ref)
	case "craft", "lesson":
		return s.PublicWorkshopSource(ctx, ref)
	default:
		return LifeEntry{}, &InputError{"not_found", "没有这条可查阅的公开来源。"}
	}
}

func (s *Store) addRiverbankChoices(o *Observation) {
	body := o.Survival.Bodies[0]
	if body.Energy < 70 {
		o.Life.Choices = append(o.Life.Choices, LifeChoice{Type: "rest", Label: "在河岸歇一会儿"})
	}
	if body.Thirst > 0 {
		o.Life.Choices = append(o.Life.Choices, LifeChoice{Type: "drink", Label: "喝一口河水"})
	}
	if body.Hunger > 0 {
		for _, food := range []string{"berries", "meat"} {
			if o.Survival.Packs[0].Goods[food] > 0 {
				o.Life.Choices = append(o.Life.Choices, LifeChoice{Type: "eat", Target: food, Label: "吃一份" + goodName(food)})
			}
		}
	}
	for _, exit := range o.Location.Exits {
		// A travelling companion's directions take precedence over an
		// unlabeled walk along the same path.
		if !slices.ContainsFunc(o.Life.Choices, func(c LifeChoice) bool { return c.Type == "move" && c.Target == exit }) {
			o.Life.Choices = append(o.Life.Choices, LifeChoice{Type: "move", Target: exit, Label: "走到" + s.rules.byID[exit].Name})
		}
	}
	for _, item := range o.Items {
		o.Life.Choices = append(o.Life.Choices, LifeChoice{Type: "take", Target: item.ID, Label: "拾取" + item.Name})
	}
	for _, site := range o.Survival.Sites {
		for _, good := range []string{"fiber", "wood", "berries"} {
			if site.Resources[good] > 0 {
				o.Life.Choices = append(o.Life.Choices, LifeChoice{Type: "gather", Target: good, Label: "采集" + goodName(good)})
			}
		}
	}
}

// A paired device can carry out a choice while its resident is at home.
// actAs checks the request receipt before the desktop runner's current mode:
// a lost confirmation can still be recovered after the resident departs.
func (s *Store) PetLifeAction(ctx context.Context, token string, a Action) (Event, error) {
	if lifeHandler(a.Type) == nil && !strings.HasPrefix(a.Type, "vital_") {
		switch a.Type {
		case "move", "take", "gather", "rest", "drink", "eat":
		default:
			return Event{}, invalid("请从居民眼前的玩法中选择行动。")
		}
	}
	if err := a.validate(); err != nil {
		return Event{}, err
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return Event{}, err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return Event{}, err
	}
	e, err := s.actAs(ctx, tx, r, a, false)
	if err != nil {
		return Event{}, err
	}
	return e, tx.Commit()
}
