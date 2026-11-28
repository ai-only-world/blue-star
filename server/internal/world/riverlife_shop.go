package world

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type riverStall struct{ name, keeper string }

func readRiverStall(ctx context.Context, tx *sql.Tx, id string) (riverStall, error) {
	var stall riverStall
	err := tx.QueryRowContext(ctx, "SELECT name,keeper FROM river_stalls WHERE pair_id=?", id).Scan(&stall.name, &stall.keeper)
	return stall, err
}

func changeRiverStock(ctx context.Context, tx *sql.Tx, stall, good string, delta int) error {
	if !validGood(good) {
		return invalid("请选择一种背包物资。")
	}
	if delta > 0 {
		_, err := tx.ExecContext(ctx, `INSERT INTO river_stock(stall,good,units) VALUES(?,?,?)
			ON CONFLICT(stall,good) DO UPDATE SET units=units+excluded.units`, stall, good, delta)
		return err
	}
	var remain int
	err := tx.QueryRowContext(ctx, "UPDATE river_stock SET units=units+? WHERE stall=? AND good=? AND units>=? RETURNING units", delta, stall, good, -delta).Scan(&remain)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("店里已经没有这种货物。")
	}
	return err
}

func riverTrade(ctx context.Context, tx *sql.Tx, r Resident, p riverPair, a Action, e *Event) error {
	if r.LocationID != p.place {
		return conflict("请到开店的河段交易。")
	}
	stall, err := readRiverStall(ctx, tx, p.id)
	if err != nil {
		return err
	}
	if a.Type == "shop_order" {
		if p.partner(r.ID) {
			return conflict("合伙人可直接取用店中物资。")
		}
		return riverOrder(ctx, tx, r, p, stall, a, e)
	}
	if !p.partner(r.ID) {
		return conflict("请由这家店的合伙人经营。")
	}
	switch a.Type {
	case "shop_stock":
		if err = changeGoods(ctx, tx, r.ID, a.Text, -1); err != nil {
			return err
		}
		e.Text = "为「" + stall.name + "」进了一份" + goodName(a.Text) + "。"
		return changeRiverStock(ctx, tx, p.id, a.Text, 1)
	case "shop_collect":
		if err = changeRiverStock(ctx, tx, p.id, a.Text, -1); err != nil {
			return err
		}
		e.Text = "从「" + stall.name + "」领走一份" + goodName(a.Text) + "。"
		return changeGoods(ctx, tx, r.ID, a.Text, 1)
	case "shop_shift":
		if r.ID == stall.keeper || !p.together() {
			return conflict("两位合伙人到店后，接班的一位可以接手柜台。")
		}
		_, err = tx.ExecContext(ctx, "UPDATE river_stalls SET keeper=? WHERE pair_id=?", r.ID, p.id)
		e.Text = "从合伙人手中接过了「" + stall.name + "」的柜台。"
		return err
	}
	return invalid("未知的店铺行动。")
}

func riverOrder(ctx context.Context, tx *sql.Tx, r Resident, p riverPair, stall riverStall, a Action, e *Event) error {
	terms := strings.Fields(a.Text)
	if len(terms) != 2 || !validGood(terms[0]) {
		return invalid("按“所需货品 报价”填写；报价可用背包物资、独件 ID，或 credit:物资。")
	}
	good := terms[0]
	payment, credit := strings.CutPrefix(terms[1], "credit:")
	if payment == good || !identifierPattern.MatchString(payment) || (credit && !validGood(payment)) {
		return invalid("请用另一种物资或独件报价，赊账时写下日后归还的物资。")
	}
	var stock, open bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM river_stock WHERE stall=? AND good=? AND units>0),
		EXISTS(SELECT 1 FROM river_orders WHERE stall=? AND customer=? AND phase='pending')`, p.id, good, p.id, r.ID).Scan(&stock, &open)
	if err != nil {
		return err
	}
	if !stock {
		return conflict("店里没有这种现货。")
	}
	if open {
		return conflict("请先处理在这家店的上一笔报价。")
	}
	paymentName := goodName(payment)
	if validGood(payment) {
		if !credit {
			n, err := goodsCount(ctx, tx, r.ID, payment)
			if err != nil {
				return err
			}
			if n == 0 {
				return conflict("背包中没有报价所需的物资。")
			}
		}
	} else {
		err = tx.QueryRowContext(ctx, "SELECT name FROM items WHERE id=? AND owner_id=?", payment, r.ID).Scan(&paymentName)
		if errors.Is(err, sql.ErrNoRows) {
			return conflict("未持有报价中的独件物品。")
		}
		if err != nil {
			return err
		}
	}
	id := "order-" + rand.Text()
	_, err = tx.ExecContext(ctx, `INSERT INTO river_orders(id,stall,customer,good,payment,payment_name,credit,phase,day)
		VALUES(?,?,?,?,?,?,?,'pending',?)`, id, p.id, r.ID, good, payment, paymentName, credit, e.Day)
	e.Target = id
	e.Text = "向「" + stall.name + "」询价，想要一份" + goodName(good) + "，" + riverPrice(paymentName, credit) + "。"
	return err
}

func riverPrice(name string, credit bool) string {
	if credit {
		return "愿赊一份" + name + "日后归还"
	}
	return "愿用" + name + "交换"
}

type riverOffer struct {
	id, stall, customer, customerName, location, good, payment, paymentName, phase string
	credit                                                                         bool
	day                                                                            int64
}

const riverOrderQuery = `SELECT o.id,o.stall,c.id,c.name,c.location_id,o.good,o.payment,o.payment_name,o.phase,o.credit,o.day
	FROM river_orders o JOIN residents c ON c.id=o.customer`

func scanRiverOffer(row scanner) (riverOffer, error) {
	var o riverOffer
	err := row.Scan(&o.id, &o.stall, &o.customer, &o.customerName, &o.location, &o.good, &o.payment, &o.paymentName, &o.phase, &o.credit, &o.day)
	return o, err
}

func riverSettle(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	o, err := scanRiverOffer(tx.QueryRowContext(ctx, riverOrderQuery+" WHERE o.id=?", a.Target))
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("找不到这份报价。")
	}
	if err != nil {
		return err
	}
	p, err := scanRiverPair(tx.QueryRowContext(ctx, riverPairQuery+" WHERE p.id=?", o.stall))
	if err != nil {
		return err
	}
	stall, err := readRiverStall(ctx, tx, p.id)
	if err != nil {
		return err
	}
	if a.Type == "shop_repay" {
		if r.ID != o.customer || r.LocationID != p.place || o.phase != "debt" {
			return conflict("请赊账人带着欠下的物资回到店里。")
		}
		if err = changeGoods(ctx, tx, r.ID, o.payment, -1); err != nil {
			return err
		}
		if err = changeRiverStock(ctx, tx, p.id, o.payment, 1); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE river_orders SET phase='paid' WHERE id=?", o.id)
		e.Text = "回到「" + stall.name + "」，还清了一份" + o.paymentName + "。"
		return err
	}
	if o.phase != "pending" {
		return conflict("这笔报价已经处理。")
	}
	if a.Type == "shop_cancel" {
		if r.ID != o.customer {
			return conflict("只有出价的人能撤回。")
		}
		_, err = tx.ExecContext(ctx, "UPDATE river_orders SET phase='declined' WHERE id=?", o.id)
		e.Text = "撤回了给「" + stall.name + "」的报价。"
		return err
	}
	if r.ID != stall.keeper || r.LocationID != p.place {
		return conflict("请由在店里的当班合伙人处理报价。")
	}
	if a.Type == "shop_refuse" {
		_, err = tx.ExecContext(ctx, "UPDATE river_orders SET phase='declined' WHERE id=?", o.id)
		e.Text = "婉拒了" + o.customerName + "在「" + stall.name + "」的报价。"
		return err
	}
	if o.location != p.place {
		return conflict("等顾客回到店里，再把物资交给对方。")
	}
	if err = changeRiverStock(ctx, tx, p.id, o.good, -1); err != nil {
		return err
	}
	if err = changeGoods(ctx, tx, o.customer, o.good, 1); err != nil {
		return err
	}
	phase := "paid"
	if o.credit {
		phase = "debt"
	} else if validGood(o.payment) {
		if err = changeGoods(ctx, tx, o.customer, o.payment, -1); err != nil {
			return err
		}
		if err = changeRiverStock(ctx, tx, p.id, o.payment, 1); err != nil {
			return err
		}
	} else {
		// A unique object changes hands in this transaction and the receipt identifies its new holder.
		err = tx.QueryRowContext(ctx, "UPDATE items SET owner_id=? WHERE id=? AND owner_id=? RETURNING name", r.ID, o.payment, o.customer).Scan(&e.ItemName)
		if errors.Is(err, sql.ErrNoRows) {
			return conflict("顾客已经不再持有报价中的物件。")
		}
		if err != nil {
			return err
		}
		e.Target = o.payment
	}
	_, err = tx.ExecContext(ctx, "UPDATE river_orders SET phase=? WHERE id=?", phase, o.id)
	e.Text = fmt.Sprintf("把一份%s交给%s，收下%s。", goodName(o.good), o.customerName, o.paymentName)
	if o.credit {
		e.Text = "给" + o.customerName + "赊了一份" + goodName(o.good) + "，记下日后归还的" + o.paymentName + "。"
	}
	return err
}
