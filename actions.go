package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

const turnWrite = 0x45a37b
const actionTTL = 30000

type actionRequest struct {
	Ticket string `json:"ticket"`
	Action string `json:"action"`
	Amount int32  `json:"amount"`
}
type actionGate struct {
	path   string
	player uint32
	basis  worldView
	ticket string
	queued *actionRequest
	at     int64
}

func (q actionRequest) allowed() bool {
	switch q.Action {
	case "adjust_gold":
		return q.Amount != 0 && q.Amount >= -100 && q.Amount <= 100
	case "heal", "restore_mana":
		return q.Amount >= 1 && q.Amount <= 10
	}
	return false
}

// No request-supplied addresses, code, item pointers or arbitrary values.
func (q actionRequest) plan(v state) (offset uintptr, before, after int32, reason string) {
	if !q.allowed() {
		return 0, 0, 0, "invalid_request"
	}
	if v.HP <= 0 || v.HP > v.MaxHP {
		return 0, 0, 0, "invalid_player"
	}
	switch q.Action {
	case "adjust_gold":
		n := int64(v.Gold) + int64(q.Amount)
		if v.Gold < 0 || n < 0 || n > 2147483647 {
			return 0, 0, 0, "balance_out_of_range"
		}
		return 0x620, v.Gold, int32(n), ""
	case "heal":
		offset, before, after = 0x12c, v.HP, v.MaxHP
	case "restore_mana":
		offset, before, after = 0x130, v.MP, v.MaxMP
	}
	if before < 0 || before >= after {
		return 0, 0, 0, "no_capacity"
	}
	return offset, before, before + min(q.Amount, after-before), ""
}

func (g *actionGate) event(l *eventLog, ms int64, name string, data object) error {
	data["ticket"] = g.ticket
	data["requested_clock"] = g.basis.clock
	b, e := json.Marshal(data)
	if e != nil {
		return e
	}
	l.seq++
	row := make([]string, 22+resolutionColumns)
	row[0], row[1], row[4], row[17] = fmt.Sprint(l.seq), fmt.Sprint(ms), name, "action_gate"
	row[len(row)-1] = string(b)
	return l.emit(row)
}
func (g *actionGate) finish(l *eventLog, ms int64, status, reason string, values object) error {
	if values == nil {
		values = object{}
	}
	values["status"] = status
	if reason != "" {
		values["reason"] = reason
	}
	if g.queued != nil {
		values["action"], values["amount"] = g.queued.Action, g.queued.Amount
	}
	err := g.event(l, ms, "action.result", values)
	g.ticket, g.queued = "", nil
	return err
}
func (g *actionGate) cancel(l *eventLog, ms int64, reason string) error {
	if g.queued != nil {
		return g.finish(l, ms, "rejected", reason, nil)
	}
	g.ticket = ""
	return nil
}

// Read only during idle time. A ticket identifies exactly one request file
// and is retired even on malformed input. No filesystem work at the turn stop.
func (g *actionGate) poll(l *eventLog, t *worldTracker, ms int64) error {
	w := t.previous
	if t.gap || w.player != g.player {
		return g.cancel(l, ms, "unstable_world")
	}
	if g.ticket != "" && (w.clock != g.basis.clock || w.area != g.basis.area || w.depth != g.basis.depth) {
		return g.cancel(l, ms, "world_changed")
	}
	if g.queued != nil {
		if ms-g.at >= actionTTL {
			return g.cancel(l, ms, "expired")
		}
		return nil
	}
	if !w.equal(t.candidate) {
		return nil
	}
	if g.ticket == "" {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		g.ticket = hex.EncodeToString(id[:])
		g.basis = w
		return g.event(l, ms, "action.ready", object{"floor": w.depth + 1, "ttl_ms": actionTTL})
	}
	path := g.path + "." + g.ticket + ".request"
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > 512 {
		return g.finish(l, ms, "rejected", "invalid_file", nil)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 513))
	dec.DisallowUnknownFields()
	var q actionRequest
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF || q.Ticket != g.ticket || !q.allowed() {
		return g.finish(l, ms, "rejected", "invalid_request", nil)
	}
	g.queued, g.at = &q, ms
	return g.event(l, ms, "action.queued", object{"action": q.Action, "amount": q.Amount})
}

func (g *actionGate) turn(l *eventLog, r reader, write func(uintptr, int32) error, ms int64) error {
	if g.queued == nil {
		g.ticket = ""
		return nil
	}
	if ms-g.at >= actionTTL {
		return g.cancel(l, ms, "expired")
	}
	w, err := r.worldView()
	b := g.basis
	if err != nil || w.player != g.player || w.area != b.area || w.depth != b.depth || int64(w.clock) != int64(b.clock)+1 {
		return g.cancel(l, ms, "world_changed")
	}
	v, err := r.sample()
	class, e := r.word(uintptr(g.player))
	if err != nil || e != nil || class != 0x5bf19c || v.Clock != w.clock {
		return g.cancel(l, ms, "invalid_player")
	}
	offset, before, after, reason := g.queued.plan(v)
	if reason != "" {
		return g.cancel(l, ms, reason)
	}
	addr := uintptr(g.player) + offset
	old, e := r.word(addr)
	if e != nil || int32(old) != before {
		return g.cancel(l, ms, "value_changed")
	}
	data := object{"before": before, "target": after, "applied_clock": w.clock, "floor": w.depth + 1}
	err = write(addr, after)
	got, e := r.word(addr)
	if e == nil {
		data["after"] = int32(got)
	}
	if err != nil || e != nil || int32(got) != after {
		return errors.Join(errors.New("action write unconfirmed, inspect game before saving"), err, e, g.finish(l, ms, "uncertain", "verification_failed", data))
	}
	return g.finish(l, ms, "applied", "", data)
}
