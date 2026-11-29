package world

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
)

var riverKinds = map[string]string{"shop": "合伙店铺", "trip": "结伴远行", "swapday": "交换一天生活"}
var riverPhases = map[string]string{"pending": "等待答复", "active": "进行中", "declined": "邀约结束", "ended": "已结束", "arrived": "已会合抵达"}

func riverChoice(v *LifeView, kind, target, label, prompt, example string) {
	v.Choices = append(v.Choices, LifeChoice{Type: kind, Target: target, Label: label, Prompt: prompt, Example: example})
}

func riverlifeView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	var destinations map[string]string
	if r != nil {
		var err error
		destinations, err = riverDestinations(ctx, tx, *r)
		if err != nil {
			return err
		}
		if err = riverInvitesView(ctx, tx, *r, day, destinations, v); err != nil {
			return err
		}
	}
	sqlText := riverPairQuery + " WHERE p.phase NOT IN ('pending','declined')"
	var args []any
	if r != nil {
		sqlText = riverPairQuery + ` WHERE p.host=?1 OR p.guest=?1 OR (p.kind='shop' AND p.phase='active' AND
		  (p.place=?2 OR EXISTS(SELECT 1 FROM river_orders o WHERE o.stall=p.id AND o.customer=?1 AND o.phase IN ('pending','debt'))))`
		args = []any{r.ID, r.LocationID}
	}
	rows, err := tx.QueryContext(ctx, sqlText+" ORDER BY (p.phase IN ('pending','active')) DESC,p.rowid DESC LIMIT 36", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanRiverPair(rows)
		if err != nil {
			return err
		}
		entry := LifeEntry{ID: p.id, Kind: p.kind, Place: p.place, Actor: p.host.ID, Day: p.createdDay,
			Title: riverKinds[p.kind], Text: p.host.Name + "与" + p.guest.Name + " · " + riverPhases[p.phase]}
		switch p.kind {
		case "shop":
			err = riverStallView(ctx, tx, p, r, v, &entry)
		case "trip":
			err = riverJourneyView(ctx, tx, p, r, day, destinations, v, &entry)
		case "swapday":
			err = riverExchangeView(ctx, tx, p, r, day, v, &entry)
		}
		if err != nil {
			return err
		}
		v.Entries = append(v.Entries, entry)
		if r != nil && p.partner(r.ID) && p.phase == "pending" {
			label := "撤回邀约"
			if r.ID == p.guest.ID {
				label = "婉拒邀约"
				if p.together() && r.LocationID == p.place {
					prompt, example := "", ""
					if p.kind == "swapday" {
						prompt, example = "告诉同伴，你平日的差事是什么。", "替我去柳湾看看水位，把走过的河段记下来。"
					}
					riverChoice(v, p.kind+"_accept", p.id, "答应"+p.host.Name+"的"+riverKinds[p.kind]+"邀约", prompt, example)
				}
			}
			riverChoice(v, p.kind+"_decline", p.id, label+" · "+riverKinds[p.kind], "", "")
		}
	}
	return rows.Err()
}

func riverPlaceOptions(dest map[string]string, except string) (string, string) {
	ids := make([]string, 0, len(dest))
	for id := range dest {
		if id != except {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return "", ""
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, dest[id]+" "+id)
	}
	return "填写目的地 ID，可选" + strings.Join(names, "、") + "。", ids[0]
}

func riverInvitesView(ctx context.Context, tx *sql.Tx, r Resident, day int64, dest map[string]string, v *LifeView) error {
	peers, err := tx.QueryContext(ctx, `SELECT id,name FROM living_residents WHERE location_id=? AND id<>? ORDER BY rowid LIMIT 5`, r.LocationID, r.ID)
	if err != nil {
		return err
	}
	defer peers.Close()
	prompt, example := riverPlaceOptions(dest, "")
	for peers.Next() {
		var id, name string
		if err := peers.Scan(&id, &name); err != nil {
			return err
		}
		// Show the answer to an existing invitation rather than another invite to the same partner.
		busy, err := riverConflicts(ctx, tx, r, id, day)
		if err != nil {
			return err
		}
		if !busy["shop"] {
			riverChoice(v, "shop_invite", id, "邀"+name+"合开一家店", "为店铺起个名字（最多 40 字）。", "芦苇渡口小铺")
		}
		if !busy["trip"] && example != "" {
			riverChoice(v, "trip_invite", id, "约"+name+"结伴远行", prompt, example)
		}
		if !busy["swapday"] {
			riverChoice(v, "swapday_invite", id, "和"+name+"交换一天生活", "留一句嘱托，说说你要交接的差事。", "上午去河边备粮，再把一份浆果送回营地。")
		}
	}
	return peers.Err()
}

func readRiverGoods(ctx context.Context, tx *sql.Tx, sqlText, id string) ([]string, map[string]int, error) {
	rows, err := tx.QueryContext(ctx, sqlText, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids := []string{}
	counts := make(map[string]int)
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		counts[id] = n
	}
	return ids, counts, rows.Err()
}

func riverStallView(ctx context.Context, tx *sql.Tx, p riverPair, r *Resident, v *LifeView, e *LifeEntry) error {
	stall, err := readRiverStall(ctx, tx, p.id)
	if err != nil {
		return err
	}
	e.Title = stall.name
	keeper, supplier := p.guest.Name, p.host.Name
	if stall.keeper == p.host.ID {
		keeper, supplier = supplier, keeper
	}
	e.Text += "。" + supplier + "筹货，" + keeper + "看店。"
	if p.phase != "active" {
		return nil
	}
	local := r != nil && r.LocationID == p.place
	var stock []string
	if r == nil || local || p.partner(r.ID) {
		ids, counts, err := readRiverGoods(ctx, tx, "SELECT good,units FROM river_stock WHERE stall=? AND units>0 ORDER BY good", p.id)
		if err != nil {
			return err
		}
		stock = ids
		shelf := []string{}
		for _, id := range stock {
			shelf = append(shelf, fmt.Sprintf("%s × %d", goodName(id), counts[id]))
		}
		if len(shelf) > 0 {
			e.Text += "货架上有" + strings.Join(shelf, "、") + "。"
		} else {
			e.Text += "货架暂空。"
		}
	}
	if local {
		pack, _, err := readRiverGoods(ctx, tx, "SELECT good,quantity FROM carried_goods WHERE resident_id=? AND quantity>0 ORDER BY good", r.ID)
		if err != nil {
			return err
		}
		if p.partner(r.ID) {
			if len(pack) > 0 {
				riverChoice(v, "shop_stock", p.id, "为「"+stall.name+"」进货", "从背包选择一份物资："+strings.Join(pack, "、"), pack[0])
			}
			if len(stock) > 0 {
				riverChoice(v, "shop_collect", p.id, "从「"+stall.name+"」领货", "选择一份店内物资："+strings.Join(stock, "、"), stock[0])
			}
			if stall.keeper != r.ID && p.together() {
				riverChoice(v, "shop_shift", p.id, "接手「"+stall.name+"」的柜台", "", "")
			}
		} else if len(stock) > 0 {
			var open bool
			err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM river_orders WHERE stall=? AND customer=? AND phase='pending')", p.id, r.ID).Scan(&open)
			if err != nil {
				return err
			}
			if !open {
				good := stock[0]
				price := "credit:wood"
				if good == "wood" {
					price = "credit:fiber"
				}
				for _, payment := range pack {
					if payment != good {
						price = payment
						break
					}
				}
				riverChoice(v, "shop_order", p.id, "向「"+stall.name+"」出价", "按“货品 报价”填写，可买 "+strings.Join(stock, "、")+"；报价可填背包物资、独件 ID，或 credit:所欠物资。", good+" "+price)
			}
		}
	}
	if r == nil {
		return nil
	}
	// Keep personal debts discoverable after leaving the shop. Other customers' terms stay at the counter.
	rows, err := tx.QueryContext(ctx, riverOrderQuery+` WHERE o.stall=? AND o.phase IN ('debt','pending') AND
		(o.customer=? OR ?) ORDER BY o.rowid DESC LIMIT 18`, p.id, r.ID, p.partner(r.ID))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		o, err := scanRiverOffer(rows)
		if err != nil {
			return err
		}
		text := o.customerName + "想要" + goodName(o.good) + "，" + riverPrice(o.paymentName, o.credit) + "。"
		label := "待答复的报价"
		switch o.phase {
		case "debt":
			label = "赊账单"
			text = o.customerName + "已领走" + goodName(o.good) + "，还欠一份" + o.paymentName + "。"
			if local && r.ID == o.customer {
				n, err := goodsCount(ctx, tx, r.ID, o.payment)
				if err != nil {
					return err
				}
				if n > 0 {
					riverChoice(v, "shop_repay", o.id, "偿还「"+stall.name+"」的"+o.paymentName, "", "")
				}
			}
		case "pending":
			if o.customer == r.ID {
				riverChoice(v, "shop_cancel", o.id, "撤回给「"+stall.name+"」的报价", "", "")
			}
			if local && r.ID == stall.keeper {
				if o.location == p.place && slices.Contains(stock, o.good) {
					riverChoice(v, "shop_serve", o.id, "接受"+o.customerName+"的报价", "", "")
				}
				riverChoice(v, "shop_refuse", o.id, "婉拒"+o.customerName+"的报价", "", "")
			}
		}
		v.Entries = append(v.Entries, LifeEntry{ID: o.id, Kind: "shop", Title: label, Parent: p.id, Text: text, Place: p.place, Actor: o.customer, Day: o.day})
	}
	return rows.Err()
}

func riverJourneyView(ctx context.Context, tx *sql.Tx, p riverPair, r *Resident, day int64, destinations map[string]string, v *LifeView, e *LifeEntry) error {
	j, err := readRiverJourney(ctx, tx, p.id)
	if err != nil {
		return err
	}
	e.Title = "结伴去" + j.destName
	if p.phase != "active" {
		return nil
	}
	if j.proposal != "" {
		e.Text += "。正在商量是否改去" + j.proposalName + "。"
	}
	if j.waitDay == day {
		waiter := p.host.Name
		if j.waiting == p.guest.ID {
			waiter = p.guest.Name
		}
		e.Text += "。" + waiter + "约好今天在" + j.meeting + "等候。"
	}
	if r == nil || !p.partner(r.ID) {
		return nil
	}
	if r.LocationID == j.dest && p.together() {
		riverChoice(v, "trip_arrive", p.id, "在"+j.destName+"和旅伴一起记下抵达", "", "")
	} else if r.LocationID != j.dest {
		step, err := riverTripStep(ctx, tx, *r, j.dest)
		if err != nil {
			return err
		}
		if step != "" {
			v.Choices = append(v.Choices, LifeChoice{Type: "move", Kind: "trip", Target: step, Label: "沿熟悉的路向" + j.destName + "前进一步"})
		}
	}
	if j.waitDay != day || j.waiting != r.ID {
		riverChoice(v, "trip_wait", p.id, "留下今天在这里等同伴的约定", "", "")
	}
	if p.together() {
		if j.proposal == "" {
			prompt, example := riverPlaceOptions(destinations, j.dest)
			if example != "" {
				riverChoice(v, "trip_reroute", p.id, "跟同伴商量改道", prompt, example)
			}
		} else {
			if r.ID != j.proposer {
				riverChoice(v, "trip_agree", p.id, "同意改道去"+j.proposalName, "", "")
			}
			riverChoice(v, "trip_keep_route", p.id, "保留原来的目的地"+j.destName, "", "")
		}
	}
	riverChoice(v, "trip_leave", p.id, "结束这次结伴", "", "")
	return nil
}

func riverExchangeView(ctx context.Context, tx *sql.Tx, p riverPair, r *Resident, day int64, v *LifeView, e *LifeEntry) error {
	if p.phase == "active" || p.phase == "ended" {
		e.Title = fmt.Sprintf("第 %d 天的换岗", p.startDay)
		if day >= p.reportDay && p.phase == "active" {
			e.Text = p.host.Name + "与" + p.guest.Name + "已换回差事，正在互写回顾。"
		}
	}
	if r == nil || !p.partner(r.ID) {
		return nil
	}
	x, err := readRiverExchange(ctx, tx, p.id)
	if err != nil {
		return err
	}
	e.Text += "。" + p.host.Name + "的嘱托：“" + x.hostDuty + "”"
	if x.guestDuty != "" {
		e.Text += "；" + p.guest.Name + "的嘱托：“" + x.guestDuty + "”"
	}
	if x.hostReport != "" {
		e.Text += "。" + p.host.Name + "回来写道：“" + x.hostReport + "”"
	}
	if x.guestReport != "" {
		e.Text += "。" + p.guest.Name + "回来写道：“" + x.guestReport + "”"
	}
	if p.phase == "active" && day >= p.reportDay && ((r.ID == p.host.ID && x.hostReport == "") || (r.ID == p.guest.ID && x.guestReport == "")) {
		n, err := riverDutyCount(ctx, tx, r.ID, x, p.reportDay)
		if err != nil {
			return err
		}
		example := fmt.Sprintf("换岗期间留下了 %d 条行动。今天回来交班。", n)
		riverChoice(v, "swapday_report", p.id, "把一天的经历写给换岗伙伴", "写下亲自做过的事和想交代的后续。", example)
	}
	return nil
}
