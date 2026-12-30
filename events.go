package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The two death sites can set the same flag in a single damage call.
// Damage sites are the actual HP subtraction, before zero clamping.
type gameSite struct {
	pc, handler uint32
	instruction string
	name        string
}

const deathFlag = 0x59ab06

const storageWalk = 0x4861f2
const storageFront = 0x48987d
const (
	storageHover    = 0x47681a
	storageWorldTip = 0x4f3d60
	storageCategory = 0x45cdc2
	storageCaption  = 0x45cf14
)

func storageTipSite(id uint32) bool {
	return id == storageHover || id == storageWorldTip || id == storageCategory || id == storageCaption
}

const storageName = 0x418d8e

// Compose just before the native cursor and tooltip passes.
const hudPresent = 0x4f584d
const hudInput = 0x4e7034

func hudSite(id uint32) bool {
	return storageTipSite(id) || id == hudPresent || id == hudInput || id == storageFront || id == storageDraw || id == storageName || id == storageWalk
}

var gameSites = [...]gameSite{
	{0x529c10, dispatch, "\x8b\x45\x1c", "dispatch"},
	{0x521a90, applyEffect, "\x8b\x4d\x1c", "effect"},
	{0x4c11eb, hurtMonster, "\x29\x8e\x2c\x01\x00\x00", "monster_damage"},
	{0x4d5140, hurtPlayer, "\x29\x87\x2c\x01\x00\x00", "player_damage"},
	{0x4c0856, deathFlag, "\xc7\x86\x2c\x04\x00\x00\x01\x00\x00\x00", "death"},
	{0x4c19cd, deathFlag, "\x89\x9e\x2c\x04\x00\x00", "death"},
	{0x439292, spellCalc, "\x89\x7c\x24\x3c", "zero_damage"},
	{0x439392, spellCalc, "\x3b\xc7", "zero_damage"},
	{0x4393b9, spellCalc, "\x8b\xf8", "zero_damage"},
	{0x4393da, spellCalc, "\x33\xd2", "zero_damage"},
	{0x43950d, spellCalc, "\x2b\x01", "zero_damage"},
	{0x4395e3, spellCalc, "\x3b\xeb", "zero_damage"},
	{0x43b854, attackCalc, "\x8b\x8f\x2c\x02\x00\x00", "zero_damage"},
	{0x43be5f, attackCalc, "\x84\xdb", "zero_damage"},
	{0x43bf3d, attackCalc, "\x2b\x87\xd0\x00\x00\x00", "zero_damage"},
	{0x43bf5b, attackCalc, "\x2b\x87\xd4\x00\x00\x00", "zero_damage"},
	{0x43bf79, attackCalc, "\x2b\x87\xd8\x00\x00\x00", "zero_damage"},
	{0x43c000, attackCalc, "\x2b\x87\xd0\x00\x00\x00", "zero_damage"},
	{0x43c01a, attackCalc, "\x2b\x87\xd4\x00\x00\x00", "zero_damage"},
	{0x43c038, attackCalc, "\x2b\x87\xd8\x00\x00\x00", "zero_damage"},
	{0x43c1ce, attackCalc, "\x8b\x97\x3c\x02\x00\x00", "zero_damage"},
	{0x43c349, attackCalc, "\x2b\xb4\x1f\xec\xfc\xff\xff", "zero_damage"},
	{0x43c42c, attackCalc, "\x80\x7c\x24\x17\x00", "zero_damage"},
	{0x43c49c, attackCalc, "\x85\xc0", "zero_damage"},
	{turnWrite, turnWrite, "\xa3\xb0\x38\x60\x00", "action_turn"},
	{itemNameSite, itemNameSite, "\x50", "item_name"},
	{itemCreated, itemCreated, "\x85\xc0", "item_created"},
	{castLookup, castLookup, "\x85\xc0", "spell_lookup"},
	{castTarget, castTarget, "\x52", "spell_target"},
	{castOrigin, castOrigin, "\x52", "spell_origin"},
	{castBegin, castBegin, "\x3b\xf8", "self_queue"},
	{castEnd, castEnd, "\x3b\xf8", "self_consumed"},
	{saveDone, saveDone, "\x81\xc4\x18\x02\x00\x00", "save_done"},
	{0x4e24cf, barChoose, "\x39\x9e\xdc\x00\x00\x00", "spell_bar_choose"},
	{0x52be1a, barCommit, "\x8b\xb0\xa4\x00\x00\x00", "spell_bar_commit"},
	{0x4e25db, barReturn, "\x8b\x4c\x24\x28", "spell_bar_return"},
	{0x4db3a0, barSave, "\x8d\xbd\x64\x06\x00\x00", "spell_bar_save"},
	{0x4db436, barSaved, "\x8b\x8d\x38\x0a\x00\x00", "spell_bar_saved"},
	{0x4dc21d, barDestroy, "\xc7\x07\x9c\xf1\x5b\x00", "spell_bar_destroy"},
	{0x40256f, barLearn, "\x8d\xbb\x64\x06\x00\x00", "spell_bar_learn"},
	{0x4026d5, barLearn, "\x8d\xbd\x64\x06\x00\x00", "spell_bar_learn"},
	{0x406d90, barLearn, "\x8d\x88\x64\x06\x00\x00", "spell_bar_learn"},
	{0x4d97e5, barLearn, "\x8d\x84\x0f\x64\x06\x00\x00", "spell_bar_learn"},
	{0x402227, barReplace, "\x89\x84\xb2\x64\x06\x00\x00", "spell_bar_replace"},
	{0x4f27e0, barDraw, "\x55", "spell_bar_draw"},
	{pickerDraw, pickerDraw, "\x33\xdb", "skill_picker_draw"},
	{pickerClick, pickerClick, "\x8b\x6c\x24\x50", "skill_picker_click"},
	{hudPresent, hudPresent, "\x80\x3d\x85\xf0\x5f\x00\x00", "HUD present"},
	{storageWalk, storageWalk, "\x80\xf9\x01", "storage walk check"},
	{storageName, storageName, "\x8b\xc6", "storage display name"},
	{storageHover, storageHover, "\x8b\xf0", "backpack hover"},
	{storageWorldTip, storageWorldTip, "\x55", "world tooltip"},
	{storageCategory, storageCategory, "\x83\xf8\x02", "storage category"},
	{storageCaption, storageCaption, "\x6a\x00", "storage caption"},
	{storageFront, storageFront, "\x8b\x8c\x24\xf0\x00\x00\x00", "storage foreground"},
	{storageDraw, storageDraw, "\x8d\x54\x24\x40", "storage furniture"},
	{storageQueue, storageQueue, "\x3b\xf0", "storage transfer"},
	{hudInput, hudInput, "\x0f\xb6\xc1", "HUD input"},
	{pursuitFound, pursuitFound, "\x83\xc4\x24", "monster search result"},
	{companionStart, companionStart, "\x8b\x86\xd8\x03\x00\x00", "companion focus"},
	{companionCandidate, companionCandidate, "\xf6\xc4\x41", "companion candidate"},
	{followX, followX, "\x3b\xc1", "companion follow X"},
	{followY, followY, "\x3b\xc1", "companion follow Y"},
	{pursuitX, pursuitX, "\x3b\xc1", "monster pursuit X"},
	{pursuitY, pursuitY, "\x3b\xc1", "monster pursuit Y"},
	{objectAmmo, objectAmmo, "\x83\xf8\x06", "ammunition tile"},
	{objectShot, objectShot, "\x85\xc0", "ammunition target"},
	{objectArea, objectArea, "\x83\xbe\x3c\x01\x00\x00\x00", "area effect tile"},
	{objectRelay, objectRelay, "\x8d\x4c\x24\x10", "objectRelay"},
	{objectFlight, objectFlight, "\x84\xc0", "objectFlight"},
	{objectFlightAlt, objectFlightAlt, "\x84\xc0", "objectFlightAlt"},
	{objectCast, objectCast, "\x83\xf8\x18", "objectCast"},
	{objectEffect, objectEffect, "\x83\xba\xfc\x00\x00\x00\x00", "objectEffect"},
	{objectPathStep, objectPathStep, "\x8b\xd7", "monster fallback step"},
	{objectSightCheck, objectSightCheck, "\xf6\xc4\x05", "monster sight range"},
	{objectGroundCheck, objectGroundCheck, "\x80\xf9\x01", "monster ground check"},
	{sightFacing, sightFacing, "\x50", "monster sight direction"},
	{randomPeace, randomPeace, "\x84\xc0", "random peaceful roll"},
}

type terminalHit struct {
	call    activeCall
	id, seq int
	clock   int32
}
type eventLog struct {
	catalog  itemCatalog
	core     bool
	enqueue  func([]string) error
	calcs    calculations
	zero     *resolution
	frames   map[activeCall]int
	terminal map[uint32]terminalHit
	tr       tracker
	trace    engineTrace
	seq      int
	out      *csv.Writer
	last     state
}

const eventHeader = "seq,elapsed_ms,clock_candidate,floor,event,source,source_id,owner,victim,victim_id,hp_before,amount,hp_after,spell,outer_spell,x,y,evidence,damage_seq,dispatch_seq,effect_seq" + extraHeader + ",world_json"

func (l *eventLog) start(w io.Writer) error {
	l.out = csv.NewWriter(w)
	return l.emit(strings.Split(eventHeader, ","))
}
func (l *eventLog) emit(row []string) error {
	if l.enqueue != nil {
		return l.enqueue(row)
	}
	if e := l.out.Write(row); e != nil {
		return e
	}
	l.out.Flush()
	return l.out.Error()
}

type hitStep struct {
	guarded    bool
	absorbed   int32
	victim     uint32
	hp, amount int32
	valid      bool
}

func readHit(r reader, site gameSite, regs *[179]uint32) hitStep {
	var h hitStep
	switch site.handler {
	case deathFlag:
		h.victim = regs[40]
		if valid(h.victim) {
			flag, e := r.word(uintptr(h.victim) + 0x42c)
			h.valid = e == nil && flag == 0
		}
		return h
	case hurtMonster:
		h.victim, h.amount = regs[40], int32(regs[43]) // ESI, ECX
	case hurtPlayer:
		h.victim, h.amount = regs[39], int32(regs[44]) // EDI, EAX
	default:
		return h
	}
	if valid(h.victim) && h.amount >= 0 {
		hp, e := r.word(uintptr(h.victim) + 0x12c)
		h.hp, h.valid = int32(hp), e == nil
	}
	return h
}

func (l *eventLog) refresh(r reader) (state, error) {
	v, e := r.sample()
	if e != nil {
		return v, e
	}
	s, e := r.collect(v, false)
	if e != nil {
		return v, e
	}
	if l.tr.prev == nil || l.tr.world != s.world || l.tr.player != s.player || v.Clock < l.last.Clock || v.Total < l.last.Total {
		l.tr.prev = nil
		l.frames = nil
		l.terminal = make(map[uint32]terminalHit)
		l.trace.names = r.traceCatalog()
	}
	l.tr.update(s)
	l.last = v
	return v, nil
}

// The player method at 0x4d4dd0 receives a reason string. Its wrapper
// at 0x4d2c20 still has the original source argument on the stack.
func (r reader) playerSource(c activeCall) (uint32, string) {
	if c.caller != 0x4d2c85 || !valid(c.node) {
		return 0, "unresolved"
	}
	node, e := r.word(uintptr(c.node))
	if e != nil || node != c.node+0x44 {
		return 0, "unresolved"
	}
	var b [24]byte
	if r(uintptr(node), b[:]) != nil || uintAt(b[:], 4) != 0x59b448 || field(b[:], 20) != c.amount {
		return 0, "unresolved"
	}
	switch uintAt(b[:], 12) {
	case 0x43c956:
		return uintAt(b[:], 16), "attack_argument"
	case 0x4397d1:
		return uintAt(b[:], 16), "effect_argument"
	}
	return 0, "unresolved"
}

func (l *eventLog) capture(r reader, site gameSite, hit hitStep, ms int64) error {
	if site.handler == deathFlag && !hit.valid {
		return nil
	}
	l.seq++
	row := make([]string, 22+resolutionColumns)
	row[0], row[1], row[4] = strconv.Itoa(l.seq), fmt.Sprint(ms), site.name
	row[5] = "unknown"
	gap := func(reason string) error {
		l.frames = nil
		clear(l.calcs)
		row[17] = reason

		return l.emit(row)
	}
	v, e := l.refresh(r)
	if e != nil {
		l.tr.prev = nil
		return gap("roster_gap")
	}
	row[2], row[3] = fmt.Sprint(v.Clock), fmt.Sprint(v.Depth+1)
	calls, ok := r.chain(l.trace.teb, false)
	if site.handler == spellCalc || site.handler == attackCalc {
		d := l.zero
		row[5], row[6], row[7] = traceActor(d.source, &l.tr)
		row[8], row[9], _ = traceActor(d.victim, &l.tr)
		row[11], row[17] = "0", "zero_total"
		if ok && len(calls) > 0 && calls[0].handler == applyEffect {
			row[13] = l.trace.spellName(r, calls[0].spell)
			for _, f := range calls {
				if f.handler == dispatch {
					row[14] = l.trace.spellName(r, f.spell)
				} else if f.handler != applyEffect {
					break
				}
			}
			if f := calls[0]; f.x >= 0 && f.x < v.Width && f.y >= 0 && f.y < v.Height {
				row[15], row[16] = fmt.Sprint(f.x), fmt.Sprint(f.y)
			}
			row[19], row[20] = l.parentLinks(calls)
		}
		copy(row[21:], d.breakdown())
		return l.emit(row)
	} else if site.handler == deathFlag {
		row[8], row[9], _ = traceActor(hit.victim, &l.tr)
		a, exists := l.tr.prev[hit.victim]
		h, seen := l.terminal[hit.victim]
		delete(l.terminal, hit.victim)
		if !exists || !a.Dead {
			return gap("flag_mismatch")
		}
		if !ok || len(calls) == 0 || !seen || !h.matches(calls[0], a, v.Clock) {
			return gap("unlinked_death")
		}
		row[18] = fmt.Sprint(h.seq)
	} else if !ok || len(calls) == 0 || calls[0].handler != site.handler {
		return gap("frame_gap")
	}
	row[19], row[20] = l.linkFrames(calls)
	c := calls[0]
	var spell, outer, source uint32
	source = c.source
	route := "caster"
	if site.handler == deathFlag {
		route = "death_flag"
	}
	if site.handler == hurtMonster {
		delete(l.terminal, hit.victim)
	}
	if site.handler == hurtPlayer || site.handler == hurtMonster {
		route = "actor_argument"
		if !hit.valid || hit.amount != c.amount || hit.victim == 0 || c.victim != 0 && hit.victim != c.victim {
			return gap("argument_mismatch")
		}
		after, err := r.word(uintptr(hit.victim) + 0x12c)
		actual := hit.amount - hit.absorbed
		if err != nil || hit.absorbed < 0 || actual < 0 || hit.absorbed != 0 && site.handler != hurtPlayer && !hit.guarded || int64(hit.hp)-int64(actual) != int64(int32(after)) {
			return gap("hp_mismatch")
		}
		row[10], row[11], row[12] = fmt.Sprint(hit.hp), fmt.Sprint(actual), fmt.Sprint(int32(after))
		row[8], row[9], _ = traceActor(hit.victim, &l.tr)
		if site.handler == hurtMonster && hit.hp > 0 && int32(after) <= 0 && row[9] != "" {
			l.terminal[hit.victim] = terminalHit{c, l.tr.prev[hit.victim].id, l.seq, v.Clock}
		}
		if site.handler == hurtPlayer {
			if hit.victim != l.tr.player {
				return gap("victim_mismatch")
			}
			source, route = r.playerSource(c)
			if route == "effect_argument" && len(calls) > 1 && calls[1].handler == applyEffect && source != calls[1].source {
				source, route = 0, "conflict"
			}
		} else if c.caller == 0x43c956 {
			route = "attack_argument"
		} else if c.caller == 0x4397d1 {
			route = "effect_argument"
		}
	}
	for _, f := range calls {
		if f.handler != dispatch && f.handler != applyEffect {
			if f.node != c.node {
				break
			}
			continue
		}
		if spell == 0 {
			spell = f.spell
			if f.x >= 0 && f.x < v.Width && f.y >= 0 && f.y < v.Height {
				row[15], row[16] = fmt.Sprint(f.x), fmt.Sprint(f.y)
			}
		}
		if f.handler == dispatch {
			outer = f.spell
		}
	}
	row[13], row[14] = l.trace.spellName(r, spell), l.trace.spellName(r, outer)
	row[5], row[6], row[7] = traceActor(source, &l.tr)
	if row[5] == "unknown" && route != "conflict" {
		route = "unresolved"
	}
	row[17] = route
	if site.handler == hurtPlayer || site.handler == hurtMonster {
		if l.core {
			row[21] = "disabled"
		} else {
			d := l.calcs.take(r, c, source, hit.victim)
			copy(row[21:], d.breakdown())
		}
	}
	return l.emit(row)
}

func (h terminalHit) matches(c activeCall, a tracked, clock int32) bool {
	return c.handler == hurtMonster && c == h.call && a.id != 0 && h.id == a.id && a.Dead && h.clock == clock
}

// A registration address can be reused on the next cast in the same turn.
// Only retain ancestors still present on the suspended stack. A new
// dispatch or effect always starts a fresh sequence, even for equal calls.
func (l *eventLog) linkFrames(calls []activeCall) (string, string) {
	active := make(map[activeCall]int)
	var launch, effect string
	blocked := false
	for i, c := range calls {
		if c.handler != applyEffect && c.handler != dispatch {
			if i != 0 {
				blocked = true
			}
			continue
		}
		seq := l.frames[c]
		if i == 0 {
			seq = l.seq
		}
		if seq != 0 {
			active[c] = seq
		}
		if blocked {
			continue
		}
		if c.handler == dispatch {
			if seq != 0 {
				launch = strconv.Itoa(seq)
			}
			blocked = true
		} else if seq != 0 && effect == "" {
			effect = strconv.Itoa(seq)
		}
	}
	l.frames = active
	return launch, effect
}
