package main

import (
	"fmt"
	"strings"
)

const (
	resolutionColumns = 17
	spellCalc         = 0x5922a2
	attackCalc        = 0x59256e
	extraHeader       = ",resolution,critical_initial,critical,haywire,block,spell_resist,armour,physical_before_armour,physical_after_armour,special_after_resist,final_reduction,base_bonus,components,resistances,weapon_inputs,block_initial,applied_bonus"
)

var channels = [16]string{"crushing", "slashing", "blasting", "piercing", "conflagratory", "hyperborean", "voltaic", "toxic", "righteous", "necromantic", "acidic", "putrefying", "transmutative", "aethereal", "asphyxiative", "existential"}

type resolution struct {
	kind, node, source, victim                        uint32
	blockInitial, initial, critical, haywire, reduced bool
	afterArmour                                       [3]int32
	raw, resist                                       [16]int32
	weapons                                           []string
	armour, bonus, applied, physical, special, total  int32
	complete, bad                                     bool
}

// The stack address distinguishes nested attacks. A new roll always
// replaces any abandoned attempt at that address, including dodges.
type calculations map[uint32]*resolution

func (m calculations) observe(r reader, s gameSite, g *[179]uint32) *resolution {
	sp := g[49]
	if !valid(sp) || sp%4 != 0 {
		return nil
	}
	offset := uint32(0xcc)
	if s.handler == attackCalc {
		offset = 0xc8
	}
	node := sp + offset
	if s.pc == 0x439292 || s.pc == 0x43b854 {
		if len(m) > 80 {
			clear(m)
		}
		d := &resolution{kind: s.handler, node: node, source: g[45], victim: g[40]}
		if s.handler == attackCalc {
			d.victim = g[39]
			d.initial = g[41]&255 != 0
			flag, err := r.word(uintptr(sp) + 0x14)
			if err != nil || flag>>24 > 1 {
				d.bad = true
				return nil
			}
			d.blockInitial = flag>>24 == 1
		} else {
			d.haywire = g[41]&255 != 0
		}
		m[node] = d
		var b [64]byte
		h, e := r.word(uintptr(node) + 4)
		if e != nil || h != s.handler || !valid(d.victim) || r(uintptr(d.victim)+0xd0, b[:]) != nil {
			d.bad = true
			return nil
		}
		for i := range d.resist {
			d.resist[i] = field(b[:], 4*i)
		}
		a, e := r.word(uintptr(d.victim) + 0x23c)
		d.armour, d.bad = int32(a), e != nil
		return nil
	}
	d := m[node]
	if d == nil || d.bad || d.kind != s.handler || d.complete {
		return nil
	}
	stack := func(offset uintptr) int32 {
		v, e := r.word(uintptr(sp) + offset)
		if e != nil {
			d.bad = true
		}
		return int32(v)
	}
	eax := int32(g[44])
	switch s.pc {
	case 0x439392:
		d.raw[0] = eax
	case 0x4393b9:
		d.raw[1] = eax
	case 0x4393da:
		d.raw[2] = eax
	case 0x43950d:
		i := int(g[39]-0x6035b8) / 4
		if i < 3 || i >= 16 || g[43] != d.victim+0xd0+uint32(i)*4 {
			d.bad = true
			return nil
		}
		d.raw[i] = eax
	case 0x4395e3:
		d.physical, d.special, d.total = stack(0x24), stack(0x18), int32(g[45])
		d.reduced = stack(0x3c) != 0
		d.complete = true
	case 0x43be5f:
		d.critical = g[41]&255 != 0
		d.bonus = eax
	case 0x43bf3d, 0x43bf5b, 0x43bf79, 0x43c000, 0x43c01a, 0x43c038:
		i := int(s.instruction[2]-0xd0) / 4
		d.weapons = append(d.weapons, fmt.Sprintf("%s=%d", channels[i], eax))
	case 0x43c1ce:
		d.applied = stack(0x30)
		for i := 0; i < 3; i++ {
			d.raw[i] = stack(0x1c + uintptr(i)*4)
		}
	case 0x43c349:
		i := int(stack(0x18))
		if i < 3 || i >= 16 || g[41] != 0x3e4+4*uint32(i) || g[39] != d.victim {
			d.bad = true
			return nil
		}
		d.raw[i] = int32(g[40])
	case 0x43c42c:
		d.reduced = uint32(stack(0x14))>>24 != 0
		for i := range d.afterArmour {
			d.afterArmour[i] = stack(0x1c + uintptr(i)*4)
			d.physical += d.afterArmour[i]
		}
		d.special = stack(0x2c)
	case 0x43c49c:
		d.total = eax
		d.complete = true
	}
	if d.complete && d.total == 0 {
		delete(m, node)
		return d
	}
	return nil
}
func (m calculations) take(r reader, c activeCall, source, victim uint32) *resolution {
	if len(m) == 0 {
		return nil
	}
	node, e := r.word(uintptr(c.node))
	if e != nil {
		return nil
	}
	if c.handler == hurtPlayer {
		if c.caller != 0x4d2c85 || node != c.node+0x44 {
			return nil
		}
		node, e = r.word(uintptr(node))
		if e != nil {
			return nil
		}
	}
	d := m[node]
	delete(m, node)
	if d == nil || !d.complete || d.source != source || d.victim != victim || d.total != c.amount {
		return nil
	}
	return d
}

func (d *resolution) breakdown() []string {
	fields := make([]string, resolutionColumns)
	fields[0] = "unverified"
	if d == nil || d.bad || !d.complete || d.physical < 0 || d.special < 0 {
		return fields
	}
	var physical, special int64
	var components, resists []string
	for i, v := range d.raw {
		if v != 0 {
			components = append(components, fmt.Sprintf("%s=%d", channels[i], v))
		}
		if d.resist[i] != 0 {
			resists = append(resists, fmt.Sprintf("%s=%d", channels[i], d.resist[i]))
		}
		x := int64(v)
		if v > 0 && (i >= 3 || d.kind == spellCalc) {
			x -= int64(d.resist[i])
		}
		if i < 3 {
			physical += x
		} else {
			special += max(int64(0), x)
		}
	}
	if max(int64(0), physical-int64(d.armour)) != int64(d.physical) || special != int64(d.special) {
		return fields
	}
	loss := int64(d.physical) + special - int64(d.total)
	expected := int64(d.physical) + special
	if d.reduced {
		expected = int64(d.physical)/4 + special/2
		if d.kind == attackCalc {
			expected = special / 2
			for _, part := range d.afterArmour {
				expected += int64(part) / 4
			}
		}
	}
	if expected != int64(d.total) || loss < 0 {
		return fields
	}
	if d.kind == attackCalc {
		fields[0] = "attack"
		fields[15], fields[16] = fmt.Sprint(d.blockInitial), fmt.Sprint(d.applied)
		fields[1], fields[2], fields[4], fields[11] = fmt.Sprint(d.initial), fmt.Sprint(d.critical), fmt.Sprint(d.reduced), fmt.Sprint(d.bonus)
	} else {
		fields[0] = "effect"
		fields[3], fields[5] = fmt.Sprint(d.haywire), fmt.Sprint(d.reduced)
	}
	fields[6], fields[7], fields[8], fields[9], fields[10] = fmt.Sprint(d.armour), fmt.Sprint(physical), fmt.Sprint(d.physical), fmt.Sprint(d.special), fmt.Sprint(loss)
	fields[12], fields[13], fields[14] = strings.Join(components, "|"), strings.Join(resists, "|"), strings.Join(d.weapons, "|")
	return fields
}
func (l *eventLog) parentLinks(calls []activeCall) (string, string) {
	var a, b string
	for _, c := range calls {
		if c.handler == applyEffect && b == "" && l.frames[c] != 0 {
			b = fmt.Sprint(l.frames[c])
		}
		if c.handler == dispatch {
			if l.frames[c] != 0 {
				a = fmt.Sprint(l.frames[c])
			}
			break
		}
	}
	return a, b
}
