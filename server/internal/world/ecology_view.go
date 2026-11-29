package world

import (
	"context"
	"database/sql"
)

// One transaction and one clock reading keep all bodies, packs and habitats
// consistent. The private observation can see supplies only in its own pack.
func ecologyView(ctx context.Context, tx *sql.Tx, locations []Location, resident *Resident, tick int64) (Ecology, error) {
	view := Ecology{Bodies: []Body{}, Packs: []Pack{}, Sites: []Habitat{}}
	filter, args := "", []any{}
	if resident != nil {
		filter, args = " WHERE resident_id=?", []any{resident.ID}
	}
	rows, err := tx.QueryContext(ctx, "SELECT resident_id,hunger,thirst,energy,updated_tick,COALESCE(f.notice,0),COALESCE(f.rounds,0),COALESCE(f.death,0) FROM vitals LEFT JOIN resident_fates f ON f.resident=resident_id"+filter+" ORDER BY resident_id", args...)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	packs := make(map[string]map[string]int)
	for rows.Next() {
		var b Body
		var from int64
		var v VitalState
		if err := rows.Scan(&b.ResidentID, &b.Hunger, &b.Thirst, &b.Energy, &from, &v.Notice, &v.Rounds, &v.Death); err != nil {
			return view, err
		}
		if v.Death > 0 {
			v.Status = "deceased"
			b.Vital = &v
		} else {
			b = projectedBody(b, from, tick)
			if v.Notice > 0 || b.Hunger == 100 || b.Thirst == 100 {
				if v.Notice == 0 {
					if err := tx.QueryRowContext(ctx, noticeAnchor, b.ResidentID).Scan(&v.Notice); err != nil {
						return view, err
					}
				}
				v.Status = "critical"
				b.Vital = &v
			}
		}
		view.Bodies = append(view.Bodies, b)
		goods := map[string]int{}
		packs[b.ResidentID] = goods
		view.Packs = append(view.Packs, Pack{ResidentID: b.ResidentID, Goods: goods})
	}
	if err = rows.Err(); err != nil {
		return view, err
	}

	goodsSQL := "SELECT resident_id,good,quantity FROM carried_goods WHERE quantity>0"
	if resident != nil {
		goodsSQL += " AND resident_id=?"
	}
	items, err := tx.QueryContext(ctx, goodsSQL, args...)
	if err != nil {
		return view, err
	}
	defer items.Close()
	for items.Next() {
		var id, good string
		var quantity int
		if err := items.Scan(&id, &good, &quantity); err != nil {
			return view, err
		}
		packs[id][good] = quantity
	}
	if err = items.Err(); err != nil {
		return view, err
	}

	patches := map[string]map[string]int{}
	for _, location := range locations {
		if resident != nil && resident.LocationID != location.ID {
			continue
		}
		resources := map[string]int{}
		view.Sites = append(view.Sites, Habitat{LocationID: location.ID, Water: true, Resources: resources})
		patches[location.ID] = resources
	}
	patchSQL := "SELECT location_id,kind,capacity,available,hours_per_unit,updated_tick FROM resource_patches"
	args = nil
	if resident != nil {
		patchSQL += " WHERE location_id=?"
		args = []any{resident.LocationID}
	}
	resources, err := tx.QueryContext(ctx, patchSQL, args...)
	if err != nil {
		return view, err
	}
	defer resources.Close()
	for resources.Next() {
		var site, kind string
		var cap, available int
		var rate, from int64
		if err := resources.Scan(&site, &kind, &cap, &available, &rate, &from); err != nil {
			return view, err
		}
		patches[site][kind] = patchAvailable(cap, available, rate, from, tick)
	}
	return view, resources.Err()
}
