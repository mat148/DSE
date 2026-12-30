package main

// Freeze subscriptions before starting the Lua worker. A damage report needs
// parent spell links, and death credit needs the preceding monster damage.
// A native drop also needs both dispatch and effect as evidence of placement.
type capturePlan struct {
	party                                 *companionRule
	spells, effects, damage, deaths, zero bool
	pursuits                              []*pursuitRule
	awareness                             []*awarenessRule
	storageRules                          []*storageRule
}

func (h *scriptHost) subscriptions() capturePlan {
	var c capturePlan
	for _, m := range h.mods {
		if m.r == nil {
			continue
		}
		if c.party == nil && m.companions != nil {
			c.party = m.companions
		}
		if m.storageRule != nil {
			c.storageRules = append(c.storageRules, m.storageRule)
		}
		if m.pursuit != nil {
			c.pursuits = append(c.pursuits, m.pursuit)
		}
		if m.awareness != nil {
			c.awareness = append(c.awareness, m.awareness)
		}
		for event := range m.handlers {
			switch event {
			case "spell.dispatch":
				c.spells = true
			case "spell.effect":
				c.effects = true
			case "damage.applied", "damage.prevented":
				c.damage = true
			case "damage.zero":
				c.zero = true
			case "monster.death":
				c.deaths = true
			}
		}
	}
	return c
}

func (p *playSession) wants(site gameSite, core bool) bool {
	c := p.capture
	if p.objects != nil && p.hud != nil && (site.handler == storageDraw || site.handler == storageWalk || site.handler == hudPresent || site.handler == hudInput) {
		return true
	}
	detail := !core && (c.zero || c.damage)
	effects := c.effects || c.damage || c.deaths || detail || len(p.drops) > 0
	if site.handler == storageCategory || site.handler == storageCaption {
		return p.hud != nil && c.hasStorage()
	}
	if storageTipSite(site.handler) || site.handler == storageFront || site.handler == storageName || site.handler == storageWalk ||
		site.handler == storageDraw || site.handler == storageQueue {
		return p.hud != nil && p.inPocket && c.hasStorage()
	}
	if site.handler == hudInput && c.hasStorage() {
		return p.hud != nil
	}
	if hudSite(site.handler) {
		return p.hud != nil && (p.regularHUD || p.inPocket && c.hasStorage())
	}
	if barSite(site.handler) {
		return p.abilities != nil && site.handler != barDraw
	}
	if barrierSite(site.handler) {
		return p.objects != nil
	}
	switch site.handler {
	case companionStart, companionCandidate:
		return p.hud != nil && c.party.active()
	case sightFacing, randomPeace:
		return c.wantsAwareness(site.handler)
	case pursuitFound:
		return c.pursuitMode() != pursuitOff
	case pursuitX:
		return p.objects != nil || p.chase.due() && c.pursuitMode() != pursuitOff
	case followX:
		return c.roleMode(follower) != pursuitOff
	case followY, pursuitY:
		return p.chase.pending.ptr != 0 && (p.chase.pending.role == follower) == (site.handler == followY)
	case saveDone:
		return true
	case turnWrite:
		return p.writes || len(p.chase.routes) > 0 && c.pursuitMode() != pursuitOff
	case itemNameSite, itemCreated:
		return len(p.drops) > 0
	case castLookup, castTarget, castOrigin:
		return p.targets
	case castBegin, castEnd:
		return len(p.spells) > 0
	case dispatch:
		return c.spells || effects || len(p.spells) > 0
	case applyEffect:
		return effects
	case hurtMonster:
		return c.damage || c.deaths || p.canGuard
	case hurtPlayer:
		return c.damage || p.canShield
	case deathFlag:
		return c.deaths
	case attackCalc, spellCalc:
		return detail
	}
	return false
}
