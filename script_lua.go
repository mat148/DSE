package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/arnodel/golua/lib/base"
	"github.com/arnodel/golua/lib/mathlib"
	"github.com/arnodel/golua/lib/stringlib"
	"github.com/arnodel/golua/lib/tablelib"
	rt "github.com/arnodel/golua/runtime"
)

const safeLua = rt.ComplyCpuSafe | rt.ComplyMemSafe | rt.ComplyTimeSafe | rt.ComplyIoSafe
const vmBudget = 32 << 20

type luaMod struct {
	owner       *scriptHost
	sprites     map[string]spritePair
	pkg         modPackage
	pursuit     *pursuitRule
	companions  *companionRule
	awareness   *awarenessRule
	storageRule *storageRule
	r           *rt.Runtime
	handlers    map[string][]rt.Value
	total       uint64
	current     *callback
	widgets     []widget
	abilities   []ability
}
type callback struct {
	objectCalls int
	event       string
	frame       *gameFrame
	data        modValues
	out         scriptOutput
	widgets     []widget
	abilities   []ability
	uiEdits     int
}

func shortText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit] + "..."
}
func (m *luaMod) close() {
	m.pursuit.stop()
	m.awareness.stop()
	m.companions.stop()
	m.storageRule.stop()
	m.closeVM()
}
func (m *luaMod) closeVM() {
	if m.r == nil {
		return
	}
	r := m.r
	m.r = nil
	m.current = nil
	m.handlers = nil
	defer func() { _ = recover() }()
	var e error
	r.Close(&e)
}
func (m *luaMod) limited(init bool, fn func() error) (err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("Lua stopped. %s", shortText(fmt.Sprint(x), 200))
		}
	}()
	limits := rt.RuntimeResources{Cpu: 250000, Memory: 2 << 20, Millis: 75}
	if init {
		limits = rt.RuntimeResources{Cpu: 1500000, Memory: 5 << 20, Millis: 300}
	}
	ctx, err := m.r.MainThread().CallContext(rt.RuntimeContextDef{HardLimits: limits, RequiredFlags: safeLua}, fn)
	if err != nil {
		return errors.New(shortText(err.Error(), 300))
	}
	m.total += ctx.UsedResources().Memory
	return nil
}
func loadScript(p modPackage) (*luaMod, error) {
	return new(luaMod).initialize(p)
}

// API 1 bindings with the required argument count for each Lua call.
var luaBindings = map[string]int{
	"sprite_png": 2, "object_info": 3, "place_wide_object": 7, "sprite": 3, "place_object": 6, "object": 1, "remove_object": 1,
	"on": 2, "pursuit": 1, "extend_pursuit": 1, "companion_controls": 2, "log": 1, "get": 1, "set": 2,
	"container": 3, "correct_facing": 0, "prevent_random_peace": 0,
	"player": 0, "monsters": 0, "actor": 1,
	"inventory": 0, "equipment": 0, "item": 1, "statuses": 0,
	"linked": 0, "can_cast": 1,
	"open_tiles": 0, "can_cast_tile": 3, "cast_tile": 3, "can_cast_at": 2, "cast_at": 2, "can_drop": 1,
	"adjust_gold": 1, "heal": 1, "shield": 2, "restore_mana": 1,
	"guard_monster": 3, "adjust_monster_hp": 2, "adjust_stack": 3,
	"cast_self": 1, "drop_item": 1,
	"ui.ability": 2, "ui.text": 2, "ui.meter": 4, "ui.button": 3, "ui.remove": 1,
}

func (m *luaMod) initialize(p modPackage) (*luaMod, error) {
	*m = luaMod{pkg: p, r: rt.New(io.Discard), handlers: make(map[string][]rt.Value)}
	r := m.r
	err := m.limited(true, func() error {
		// No package, file, bytecode, native, OS, debug or coroutine loaders.
		base.Load(r)
		env := r.GlobalEnv()
		for _, name := range []string{"dofile", "loadfile", "load", "print", "warn", "collectgarbage", "setmetatable", "getmetatable"} {
			r.SetEnv(env, name, rt.NilValue)
		}
		mathPkg, _ := mathlib.LibLoader.Load(r)
		str, _ := stringlib.LibLoader.Load(r)
		for _, name := range []string{"dump", "pack", "packsize", "unpack"} {
			r.SetEnv(str.AsTable(), name, rt.NilValue)
		}
		tbl, _ := tablelib.LibLoader.Load(r)
		r.SetEnv(env, "math", mathPkg)
		r.SetEnv(env, "string", str)
		r.SetEnv(env, "table", tbl)
		api := r.NewTable()
		ui := r.NewTable()
		r.SetEnv(api, "ui", rt.TableValue(ui))
		r.SetEnv(api, "api", rt.IntValue(modAPI))
		r.SetEnv(api, "version", rt.StringValue(alphaVersion))
		r.SetEnv(api, "mod_id", rt.StringValue(p.ID))
		for name, n := range luaBindings {
			table, field := api, name
			if strings.HasPrefix(name, "ui.") {
				table, field = ui, name[3:]
			}
			fn := r.SetEnvGoFunc(table, field, func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
				if c.NArgs() != n || len(c.Etc()) != 0 {
					return nil, fmt.Errorf("dse.%s expects %d arguments", name, n)
				}
				r.RequireCPU(20)
				return m.invoke(name, c)
			}, n, true)
			rt.SolemnlyDeclareCompliance(safeLua, fn)
		}
		r.SetEnv(env, "dse", rt.TableValue(api))
		main, err := r.CompileAndLoadLuaChunk(p.ID+"/main.lua", p.source, rt.TableValue(env))
		if err != nil {
			return err
		}
		if _, err = rt.Call1(r.MainThread(), rt.FunctionValue(main)); err != nil {
			return err
		}
		if len(m.handlers) == 0 && m.pursuit == nil && m.awareness == nil && m.companions == nil && m.storageRule == nil && len(m.pkg.content) == 0 {
			return errors.New("main.lua registered no events")
		}
		return nil
	})
	if err != nil {
		m.close()
		return nil, err
	}
	return m, nil
}
func (m *luaMod) deliver(ev object, frame *gameFrame, data modValues) (modValues, scriptOutput, error) {
	// Accumulated allocation is an upper bound, including discarded tables.
	// Recycle the VM between events. Only dse.set is durable across this point.
	if m.total >= vmBudget {
		widgets, abilities := m.widgets, m.abilities
		// The game thread keeps the original registration through VM recycling.
		party := m.companions
		rule, awareness, storageRule := m.pursuit, m.awareness, m.storageRule
		m.closeVM()
		owner := m.owner
		_, err := m.initialize(m.pkg)
		m.owner = owner
		m.widgets, m.abilities = widgets, abilities
		if err != nil {
			rule.stop()
			party.stop()
			awareness.stop()
			storageRule.stop()
			return nil, scriptOutput{}, err
		}
		if !party.same(m.companions) || rule.extensions() != m.pursuit.extensions() || rule.mode() != m.pursuit.mode() || !awareness.same(m.awareness) || !storageRule.same(m.storageRule) {
			rule.stop()
			party.stop()
			awareness.stop()
			storageRule.stop()
			return nil, scriptOutput{}, errors.New("load-time policy changed on reload")
		}
		m.companions = party
		m.pursuit, m.awareness, m.storageRule = rule, awareness, storageRule
	}
	if data == nil {
		data = modValues{}
	}
	c := &callback{abilities: slices.Clone(m.abilities), widgets: m.widgets, event: ev["type"].(string), frame: frame, data: maps.Clone(data)}
	m.current = c
	defer func() { m.current = nil }()
	err := m.limited(false, func() error {
		for _, fn := range m.handlers[c.event] {
			if _, e := rt.Call1(m.r.MainThread(), fn, toLua(m.r, ev)); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return nil, scriptOutput{}, err
	}
	m.widgets, m.abilities = c.widgets, c.abilities
	return c.data, c.out, nil
}

func toLua(r *rt.Runtime, v any) rt.Value {
	switch x := v.(type) {
	case string:
		r.RequireBytes(len(x))
		return rt.StringValue(x)
	case bool:
		return rt.BoolValue(x)
	case int:
		return rt.IntValue(int64(x))
	case int64:
		return rt.IntValue(x)
	case int32:
		return rt.IntValue(int64(x))
	case uint32:
		return rt.IntValue(int64(x))
	case float64:
		if math.Trunc(x) == x && math.Abs(x) <= 9007199254740991 {
			return rt.IntValue(int64(x))
		}
		return rt.FloatValue(x)
	case json.Number:
		n, e := x.Int64()
		if e == nil {
			return rt.IntValue(n)
		}
	case object:
		t := r.NewTable()
		for k, v := range x {
			if v != nil {
				r.SetEnv(t, k, toLua(r, v))
			}
		}
		return rt.TableValue(t)
	case map[string]any:
		return toLua(r, object(x))
	case []object:
		t := r.NewTable()
		for i, v := range x {
			r.SetTable(t, rt.IntValue(int64(i+1)), toLua(r, v))
		}
		return rt.TableValue(t)
	case []any:
		t := r.NewTable()
		for i, v := range x {
			r.SetTable(t, rt.IntValue(int64(i+1)), toLua(r, v))
		}
		return rt.TableValue(t)
	}
	return rt.NilValue
}
func valueFromLua(v rt.Value) (any, bool) {
	if v.IsNil() {
		return nil, true
	}
	if n, ok := v.TryInt(); ok {
		return n, dataValue(n)
	}
	if n, ok := v.TryFloat(); ok {
		return n, dataValue(n)
	}
	if s, ok := v.TryString(); ok {
		return strings.Clone(s), dataValue(s)
	}
	if b, ok := v.TryBool(); ok {
		return b, true
	}
	return nil, false
}
func intArg(c *rt.GoCont, i int) (int32, error) {
	n, ok := c.Arg(i).TryInt()
	if !ok || n < math.MinInt32 || n > math.MaxInt32 {
		return 0, fmt.Errorf("argument %d must be a 32-bit integer", i+1)
	}
	return int32(n), nil
}
func (m *luaMod) invoke(name string, c *rt.GoCont) (rt.Cont, error) {
	r := m.r
	ret := func(v any) (rt.Cont, error) { return c.PushingNext1(r, toLua(r, v)), nil }
	no := func(s string) (rt.Cont, error) { return c.PushingNext(r, rt.BoolValue(false), rt.StringValue(s)), nil }
	a := m.current
	switch name {
	case "sprite_png", "object_info", "place_wide_object", "sprite", "place_object", "object", "remove_object":
		return m.objectAPI(name, c)
	}
	if name == "container" {
		perm := containerPermission
		label, ok := c.Arg(0).TryString()
		rule := &storageRule{label: label}
		if !m.pkg.declaresContainer(label) {
			return nil, errors.New("container requires a matching sleeve item in this package")
		}
		panel, ok1 := c.Arg(1).TryString()
		sprite, ok2 := c.Arg(2).TryString()
		if !ok1 || !ok2 || !rule.appearance(m.pkg, panel, sprite) {
			return nil, errors.New("invalid container panel or sprite")
		}
		if a != nil || m.storageRule != nil || !ok || !plain(label, 8) || len(label) < 4 || strings.ContainsAny(label, "%#()") || !slices.Contains(m.pkg.Permissions, perm) {
			return nil, errors.New("register one portable container at load time with the storage permission and a 4-8 byte label")
		}
		m.storageRule = rule
		return c.Next(), nil
	}
	if name == "correct_facing" || name == "prevent_random_peace" {
		permission := visionPermission
		if name == "prevent_random_peace" {
			permission = peacePermission
		}
		if a != nil || !slices.Contains(m.pkg.Permissions, permission) {
			return nil, fmt.Errorf("register %s at load time with %s permission", name, permission)
		}
		if m.awareness == nil {
			m.awareness = &awarenessRule{allowPeace: m.pkg.allowRandomPeace}
		}
		flag := &m.awareness.facing
		if name == "prevent_random_peace" {
			flag = &m.awareness.preventPeace
		}
		if *flag {
			return nil, fmt.Errorf("register %s only once", name)
		}
		*flag = true
		return c.Next(), nil
	}
	if name == "companion_controls" {
		key, ok := c.Arg(0).TryString()
		markers, yes := c.Arg(1).TryBool()
		mode, known := map[string]stance{"aggressive": aggressive, "defensive": defensive, "passive": passive}[key]
		if !ok || !yes || !known || a != nil || m.companions != nil || !slices.Contains(m.pkg.Permissions, companionPermission) || !slices.Contains(m.pkg.Permissions, "ui.hud") {
			return nil, errors.New("companion_controls needs a stance, a map marker boolean, companion.orders and ui.hud at load time")
		}
		m.companions = &companionRule{mode: mode, markers: markers}
		return c.Next(), nil
	}
	if name == "extend_pursuit" {
		if a != nil || m.pursuit == nil {
			return nil, errors.New("extend_pursuit requires a pursuit policy at load time")
		}
		group, ok := c.Arg(0).TryString()
		role := map[string]pursuitRole{"followers": follower, "shopkeepers": shopkeeper}[group]
		if !ok || role == enemy || m.pursuit.extra&(1<<role) != 0 {
			return nil, errors.New("extend_pursuit accepts followers or shopkeepers once each")
		}
		m.pursuit.extra |= 1 << role
		return c.Next(), nil
	}
	if name == "pursuit" {
		mode, ok := c.Arg(0).TryString()
		if a != nil || m.pursuit != nil || !slices.Contains(m.pkg.Permissions, "monster.pursuit") {
			return nil, errors.New("register pursuit once at load time with monster.pursuit permission")
		}
		if !ok || (mode != "fixed" && mode != "adaptive" && mode != "intercept") {
			return nil, errors.New("pursuit expects fixed, adaptive or intercept")
		}
		m.pursuit = &pursuitRule{policy: pursuitFixed}
		if mode == "adaptive" {
			m.pursuit.policy = pursuitAdaptive
		} else if mode == "intercept" {
			m.pursuit.policy = pursuitIntercept
		}
		return c.Next(), nil
	}
	if name == "on" {
		ev, e := c.StringArg(0)
		if e != nil {
			return nil, e
		}
		if a != nil || !slices.Contains(eventNames, ev) || len(m.handlers[ev]) >= 4 {
			return nil, errors.New("unknown event, late registration or too many handlers")
		}
		if _, ok := c.Arg(1).TryClosure(); !ok {
			return nil, errors.New("event handler must be a Lua function")
		}
		m.handlers[ev] = append(m.handlers[ev], c.Arg(1))
		return c.Next(), nil
	}
	if a == nil {
		return nil, errors.New("use the DSE API inside an event handler")
	}
	if strings.HasPrefix(name, "ui.") {
		if name == "ui.ability" {
			if e := m.editAbility(c); e != nil {
				return nil, e
			}
			return ret(true)
		}
		if err := m.editWidget(name, c); err != nil {
			return nil, err
		}
		return ret(true)
	}
	f := a.frame
	switch name {
	case "player":
		return ret(f.player())
	case "linked":
		return ret(f.linked)
	case "monsters":
		r.RequireCPU(uint64(len(f.actors)) * 10)
		return ret(f.monsters())
	case "item":
		key, e := c.StringArg(0)
		if e != nil {
			return nil, e
		}
		if len(key) > 512 {
			return ret(nil)
		}
		info, ok := f.catalog.byName[key]
		if !ok {
			return ret(nil)
		}
		return ret(object{"name": info.name, "kind": info.kind, "subtype": info.subtype})
	case "equipment":
		return ret(f.w.gear.public(f.catalog))
	case "inventory":
		return ret(f.inventory())
	case "statuses":
		return ret(f.statuses())
	case "actor":
		id, e := intArg(c, 0)
		if e != nil {
			return nil, e
		}
		if id < 1 {
			return ret(nil)
		}
		actor, ok := f.actor(int(id))
		if !ok {
			return ret(nil)
		}
		return ret(f.describeActor(actor))
	case "open_tiles":
		return ret(f.openTiles())
	case "can_cast_tile":
		key, e := c.StringArg(0)
		if e != nil {
			return nil, e
		}
		if len(key) > 128 {
			return ret(false)
		}
		x, e := intArg(c, 1)
		if e != nil {
			return nil, e
		}
		y, e := intArg(c, 2)
		if e != nil {
			return nil, e
		}
		cmd := modCommand{mod: m.pkg.ID, action: "cast_tile", tile: mapTile{x, y}, spell: tilePrefix + key}
		return ret(m.pkg.permits(cmd) && f.accepts(cmd) == "")
	case "can_cast_at":
		key, err := c.StringArg(0)
		if err != nil {
			return nil, err
		}
		id, err := intArg(c, 1)
		if err != nil {
			return nil, err
		}
		if len(key) > 128 {
			return ret(false)
		}
		cmd := modCommand{mod: m.pkg.ID, action: "cast_at", id: int(id), spell: targetPrefix + key}
		return ret(m.pkg.permits(cmd) && f.accepts(cmd) == "")
	case "can_cast", "can_drop":
		key, e := c.StringArg(0)
		if e != nil {
			return nil, e
		}
		if name == "can_drop" {
			return ret(f.linked && slices.Contains(m.pkg.Drops, key) && f.spells[giftPrefix+key])
		}
		return ret(f.linked && slices.Contains(m.pkg.SelfSpells, key) && f.spells[key])
	case "log":
		s, e := c.StringArg(0)
		if e != nil {
			return nil, e
		}
		if len(s) > 512 || len(a.out.messages) >= 6 {
			return no("log_limit")
		}
		a.out.messages = append(a.out.messages, modMessage{m.pkg.ID, shortText(s, 240)})
		return ret(true)
	case "get", "set":
		k, e := c.StringArg(0)
		if e != nil || !dataKey.MatchString(k) || strings.HasPrefix(k, objectKey) && slices.Contains(m.pkg.Permissions, objectGrant) {
			return nil, errors.New("invalid data key")
		}
		if name == "get" {
			return ret(a.data[k])
		}
		value, ok := valueFromLua(c.Arg(1))
		if !ok {
			return nil, errors.New("expected a bounded string, number, boolean or nil")
		}
		if value == nil {
			delete(a.data, k)
			return ret(true)
		}
		if _, ok = a.data[k]; !ok && len(a.data) >= 64 {
			return nil, errors.New("mod data limit exceeded")
		}
		a.data[strings.Clone(k)] = value
		return ret(true)
	}
	if !permitsAction(a.event) {
		return no("event_read_only")
	}
	if len(a.out.commands) >= 4 {
		return no("action_limit")
	}
	q := modCommand{mod: m.pkg.ID, action: name}
	var e error
	switch name {
	case "cast_tile", "cast_at", "cast_self", "drop_item":
		q.spell, e = c.StringArg(0)
		if e == nil && len(q.spell) > 128 {
			return no("invalid_argument")
		}
		if name == "cast_tile" && e == nil {
			q.spell = tilePrefix + q.spell
			q.tile.x, e = intArg(c, 1)
			if e == nil {
				q.tile.y, e = intArg(c, 2)
			}
		}
		if name == "cast_at" && e == nil {
			var id int32
			id, e = intArg(c, 1)
			q.id, q.spell = int(id), targetPrefix+q.spell
		}
		if name == "drop_item" {
			q.spell = giftPrefix + q.spell
		}
	case "shield":
		q.amount, e = intArg(c, 0)
		if e == nil {
			q.duration, e = intArg(c, 1)
		}
	case "adjust_monster_hp", "guard_monster":
		var id int32
		id, e = intArg(c, 0)
		q.id = int(id)
		if e == nil {
			q.amount, e = intArg(c, 1)
		}
		if name == "guard_monster" && e == nil {
			q.duration, e = intArg(c, 2)
		}
	case "adjust_stack":
		var container string
		var index int32
		container, e = c.StringArg(0)
		if e == nil {
			index, e = intArg(c, 1)
		}
		if e == nil {
			q.amount, e = intArg(c, 2)
		}
		q.index = slotIndex(container, int(index))
	default:
		q.amount, e = intArg(c, 0)
	}
	if e != nil {
		return nil, e
	}
	if !q.allowed() {
		return no("invalid_argument")
	}
	if !m.pkg.permits(q) {
		return no("permission_denied")
	}
	if why := f.accepts(q); why != "" {
		return no(why)
	}
	for _, other := range a.out.commands {
		if q.resource() == other.resource() {
			return no("conflict")
		}
	}
	a.out.commands = append(a.out.commands, q)
	return ret(true)
}
