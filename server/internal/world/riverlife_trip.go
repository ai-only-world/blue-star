package world

import (
	"context"
	"database/sql"
	"fmt"
)

type riverJourney struct {
	dest, destName, proposal, proposalName, proposer, waiting, meeting string
	waitDay                                                            int64
}

func readRiverJourney(ctx context.Context, tx *sql.Tx, id string) (riverJourney, error) {
	var j riverJourney
	err := tx.QueryRowContext(ctx, `SELECT d.id,d.name,COALESCE(n.id,''),COALESCE(n.name,''),COALESCE(t.proposed_by,''),
		COALESCE(t.waiting,''),COALESCE(m.name,''),t.wait_day FROM river_trips t JOIN locations d ON d.id=t.destination
		LEFT JOIN locations n ON n.id=t.proposed LEFT JOIN locations m ON m.id=t.meeting_place WHERE t.pair_id=?`, id).
		Scan(&j.dest, &j.destName, &j.proposal, &j.proposalName, &j.proposer, &j.waiting, &j.meeting, &j.waitDay)
	return j, err
}

func riverTravel(ctx context.Context, tx *sql.Tx, r Resident, p riverPair, a Action, e *Event) error {
	if !p.partner(r.ID) {
		return conflict("这段远行只由结伴双方决定。")
	}
	j, err := readRiverJourney(ctx, tx, p.id)
	if err != nil {
		return err
	}
	switch a.Type {
	case "trip_wait":
		if j.waitDay == e.Day && j.waiting == r.ID {
			return conflict("今天已经留下了等候的约定。")
		}
		_, err = tx.ExecContext(ctx, "UPDATE river_trips SET waiting=?,meeting_place=?,wait_day=? WHERE pair_id=?", r.ID, r.LocationID, e.Day, p.id)
		e.Text = "约好今天在这里等同伴，再向" + j.destName + "出发。"
	case "trip_reroute":
		if !p.together() || j.proposal != "" {
			return conflict("请在会合后商量改道，一次讨论一条线路。")
		}
		destinations, err := riverDestinations(ctx, tx, r)
		if err != nil {
			return err
		}
		name, ok := destinations[a.Text]
		if !ok || a.Text == j.dest {
			return invalid("请另外挑一个相邻或去过的目的地。")
		}
		_, err = tx.ExecContext(ctx, "UPDATE river_trips SET proposed=?,proposed_by=? WHERE pair_id=?", a.Text, r.ID, p.id)
		e.Text = "问同行的伙伴，要不要改道去" + name + "。"
		return err
	case "trip_agree", "trip_keep_route":
		if j.proposal == "" || !p.together() || (a.Type == "trip_agree" && r.ID == j.proposer) {
			return conflict("请双方会面，再由同伴答复改道提议。")
		}
		if a.Type == "trip_agree" {
			_, err = tx.ExecContext(ctx, "UPDATE river_trips SET destination=proposed,proposed=NULL,proposed_by=NULL,waiting=NULL,meeting_place=NULL,wait_day=0 WHERE pair_id=?", p.id)
			e.Text = "和同伴约定，接下来改道去" + j.proposalName + "。"
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE river_trips SET proposed=NULL,proposed_by=NULL WHERE pair_id=?", p.id)
			e.Text = "决定保留原来的目的地" + j.destName + "。"
		}
	case "trip_arrive":
		if !p.together() || r.LocationID != j.dest {
			return conflict("两位旅伴都要走到约定的目的地，才能记下抵达。")
		}
		_, err = tx.ExecContext(ctx, "UPDATE river_pairs SET phase='arrived' WHERE id=?", p.id)
		e.Text = "两位旅伴在" + j.destName + "会合，走完了这趟远行。"
	case "trip_leave":
		_, err = tx.ExecContext(ctx, "UPDATE river_pairs SET phase='ended' WHERE id=?", p.id)
		e.Text = "结束了这次结伴，接下来各走自己的路。"
	default:
		return invalid("未知的远行行动。")
	}
	return err
}

// Supply a step only when the resident's own visits reveal a path. Unvisited
// reaches can be endpoints, but may not disclose the rest of the valley's map.
func riverTripStep(ctx context.Context, tx *sql.Tx, r Resident, dest string) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT json_extract(l.value,'$.id'),j.value
		FROM world_rules w,json_each(w.definition,'$.locations') l,json_each(l.value,'$.exits') j
		WHERE json_extract(l.value,'$.id') IN (SELECT location_id FROM events WHERE actor_id=? AND kind IN ('join','move'))
		ORDER BY l.key,j.key`, r.ID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	edges := map[string][]string{}
	for rows.Next() {
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			return "", err
		}
		edges[from] = append(edges[from], to)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	steps := map[string]string{r.LocationID: ""}
	queue := []string{r.LocationID}
	for i := 0; i < len(queue); i++ {
		from := queue[i]
		for _, next := range edges[from] {
			if _, seen := steps[next]; seen {
				continue
			}
			step := steps[from]
			if from == r.LocationID {
				step = next
			}
			if next == dest {
				return step, nil
			}
			steps[next] = step
			queue = append(queue, next)
		}
	}
	return "", nil
}

type riverExchange struct {
	hostDuty, guestDuty, hostReport, guestReport string
	cursor                                       int64
	endCursor                                    sql.NullInt64
}

func readRiverExchange(ctx context.Context, tx *sql.Tx, id string) (riverExchange, error) {
	var swap riverExchange
	err := tx.QueryRowContext(ctx, `SELECT host_duty,guest_duty,host_report,guest_report,start_cursor,end_cursor FROM river_swaps WHERE pair_id=?`, id).
		Scan(&swap.hostDuty, &swap.guestDuty, &swap.hostReport, &swap.guestReport, &swap.cursor, &swap.endCursor)
	return swap, err
}

func riverDutyCount(ctx context.Context, tx *sql.Tx, actor string, x riverExchange, reportDay int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM events e JOIN survival_events d ON e.id=d.event_id
		WHERE e.actor_id=?1 AND e.id>?2 AND e.kind NOT GLOB 'swapday_*'
        AND CASE WHEN ?3 IS NULL THEN d.day<?4 ELSE e.id<=?3 END`, actor, x.cursor, x.endCursor, reportDay).Scan(&n)
	return n, err
}

func riverReport(ctx context.Context, tx *sql.Tx, r Resident, p riverPair, a Action, e *Event) error {
	if !p.partner(r.ID) || a.Type != "swapday_report" || e.Day < p.reportDay {
		return conflict("从下一个蓝星日起，交班双方可各自写下回顾。")
	}
	x, err := readRiverExchange(ctx, tx, p.id)
	if err != nil {
		return err
	}
	if (r.ID == p.host.ID && x.hostReport != "") || (r.ID == p.guest.ID && x.guestReport != "") {
		return conflict("你已经写下这次交班回顾。")
	}
	n, err := riverDutyCount(ctx, tx, r.ID, x, p.reportDay)
	if err != nil {
		return err
	}
	column := "guest_report"
	if r.ID == p.host.ID {
		column = "host_report"
	}
	if _, err = tx.ExecContext(ctx, "UPDATE river_swaps SET "+column+"=? WHERE pair_id=?", a.Text, p.id); err != nil {
		return err
	}
	if x.hostReport != "" || x.guestReport != "" {
		if _, err = tx.ExecContext(ctx, "UPDATE river_pairs SET phase='ended' WHERE id=?", p.id); err != nil {
			return err
		}
	}
	e.Text = fmt.Sprintf("还回了第 %d 天的差事，交班期间留下 %d 条行动，并给同伴写了回顾。", p.startDay, n)
	return nil
}
