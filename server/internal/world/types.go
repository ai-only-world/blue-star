// Package world stores Blue Star's terrain, residents and observable history.
package world

type Location struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	X           int      `json:"x"`
	Y           int      `json:"y"`
	Exits       []string `json:"exits"`
}

type Resident struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	LocationID string `json:"location_id"`
}

type Item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// A SceneItem is either on the ground at a location or carried by a resident.
type SceneItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	LocationID string `json:"location_id,omitempty"`
	OwnerID    string `json:"owner_id,omitempty"`
}

type Action struct {
	Notice    int64  `json:"notice,omitempty"`
	RequestID string `json:"request_id"`
	Type      string `json:"type"`
	Target    string `json:"target,omitempty"`
	Text      string `json:"text,omitempty"`
}

type Event struct {
	Day         int64  `json:"day,omitempty"`
	ID          int64  `json:"id"`
	Type        string `json:"type"`
	ActorID     string `json:"actor_id"`
	ActorName   string `json:"actor_name"`
	LocationID  string `json:"location_id"`
	Text        string `json:"text"`
	At          string `json:"at"`
	Target      string `json:"target,omitempty"`
	RecipientID string `json:"recipient_id,omitempty"`
	ItemName    string `json:"item_name,omitempty"`
}

type Page struct {
	Events  []Event `json:"events"`
	Cursor  int64   `json:"cursor"`
	HasMore bool    `json:"has_more"`
}

type Snapshot struct {
	Survival  *Survival   `json:"survival,omitempty"`
	Items     []SceneItem `json:"items"`
	Locations []Location  `json:"locations"`
	Residents []Resident  `json:"residents"`
	Events    []Event     `json:"events"`
	Cursor    int64       `json:"cursor"`
}

type Observation struct {
	Life      LifeView   `json:"life"`
	Bottles   []Bottle   `json:"bottles,omitempty"`
	Survival  *Survival  `json:"survival"`
	Self      Resident   `json:"self"`
	Location  Location   `json:"location"`
	Nearby    []Resident `json:"nearby"`
	Items     []Item     `json:"items"`
	Inventory []Item     `json:"inventory"`
	Heard     []Event    `json:"heard"`
	Cursor    int64      `json:"cursor"`
	HasMore   bool       `json:"has_more"`
}

type InputError struct{ Code, Message string }

func (e *InputError) Error() string { return e.Message }
func invalid(message string) error  { return &InputError{"invalid", message} }
func conflict(message string) error { return &InputError{"conflict", message} }
