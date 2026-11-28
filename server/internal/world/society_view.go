package world

import (
	"context"
	"database/sql"
)

// A visitor sees the settlement underfoot and tribes based there. Members can
// still consult the agreements they share with their own tribe while travelling.
func societyView(ctx context.Context, tx *sql.Tx, resident *Resident) (Society, error) {
	society := Society{Camps: []Camp{}, Tribes: []Tribe{}}
	campScope, tribeScope := "", ""
	var campArgs, tribeArgs []any
	if resident != nil {
		campScope = " WHERE c.location_id=?"
		campArgs = []any{resident.LocationID}
		tribeScope = " WHERE t.location_id=? OR t.id=(SELECT tribe_id FROM tribe_members WHERE resident_id=?)"
		tribeArgs = []any{resident.LocationID, resident.ID}
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.location_id,c.progress,COALESCE(s.good,''),COALESCE(s.quantity,0)
		FROM camps c LEFT JOIN camp_stock s ON s.location_id=c.location_id AND s.quantity>0`+
		campScope+" ORDER BY c.location_id,s.good", campArgs...)
	if err != nil {
		return society, err
	}
	for rows.Next() {
		var location, good string
		var progress, quantity int
		if err = rows.Scan(&location, &progress, &good, &quantity); err != nil {
			rows.Close()
			return society, err
		}
		n := len(society.Camps)
		if n == 0 || society.Camps[n-1].LocationID != location {
			society.Camps = append(society.Camps, Camp{LocationID: location, Progress: progress, Required: shelterCost, Complete: progress >= shelterCost, Stock: map[string]int{}})
		}
		if good != "" {
			society.Camps[len(society.Camps)-1].Stock[good] = quantity
		}
	}
	if err = rows.Err(); err != nil {
		return society, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT t.id,t.name,t.location_id,t.founder_id,COALESCE(m.resident_id,'') FROM tribes t
		LEFT JOIN tribe_members m ON m.tribe_id=t.id`+tribeScope+" ORDER BY t.rowid,m.rowid", tribeArgs...)
	if err != nil {
		return society, err
	}
	tribes := map[string]int{}
	for rows.Next() {
		var t Tribe
		var member string
		if err = rows.Scan(&t.ID, &t.Name, &t.LocationID, &t.FounderID, &member); err != nil {
			rows.Close()
			return society, err
		}
		idx, exists := tribes[t.ID]
		if !exists {
			idx = len(society.Tribes)
			tribes[t.ID] = idx
			t.Members = []string{}
			t.Agreements = []Agreement{}
			society.Tribes = append(society.Tribes, t)
		}
		if member != "" {
			society.Tribes[idx].Members = append(society.Tribes[idx].Members, member)
		}
	}
	if err = rows.Err(); err != nil {
		return society, err
	}
	if len(society.Tribes) == 0 {
		return society, nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT a.tribe_id,a.id,a.text,a.author_id,a.created_day,a.withdrawn,COALESCE(e.resident_id,'')
		FROM tribes t JOIN agreements a ON a.tribe_id=t.id LEFT JOIN endorsements e ON e.agreement_id=a.id`+
		tribeScope+" ORDER BY t.rowid,a.rowid,e.rowid", tribeArgs...)
	if err != nil {
		return society, err
	}
	defer rows.Close()
	for rows.Next() {
		var tribeID, signer string
		var a Agreement
		if err = rows.Scan(&tribeID, &a.ID, &a.Text, &a.AuthorID, &a.CreatedDay, &a.Withdrawn, &signer); err != nil {
			return society, err
		}
		t := &society.Tribes[tribes[tribeID]]
		n := len(t.Agreements)
		if n == 0 || t.Agreements[n-1].ID != a.ID {
			a.Endorsements = []string{}
			t.Agreements = append(t.Agreements, a)
		}
		if signer != "" {
			a := &t.Agreements[len(t.Agreements)-1]
			a.Endorsements = append(a.Endorsements, signer)
		}
	}
	return society, rows.Err()
}
