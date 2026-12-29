package main

// The two hand labels follow their positions on the character screen.
// Use the twelve visible slots, not the secondary weapon/armor caches.
// The engine can replace an item with a different instance of the same kind.
var equipmentSlots = [...]string{
	"left_hand", "right_hand", "chest", "lower_ring", "upper_ring", "feet",
	"head", "neck", "ranged", "waist", "hands", "legs",
}

type equipmentView struct {
	ready    bool
	items    [len(equipmentSlots)]itemState
	pointers [len(equipmentSlots)]uint32
}

func (r reader) equipment(player uint32) equipmentView {
	var view equipmentView
	var data [len(equipmentSlots) * 4]byte
	if !valid(player) || r(uintptr(player)+0x73c, data[:]) != nil {
		return equipmentView{}
	}
	for i := range view.items {
		ptr := uintAt(data[:], i*4)
		if ptr == 0 {
			continue
		}
		var item [0x98]byte
		if !valid(ptr) || ptr%4 != 0 || r(uintptr(ptr), item[:]) != nil {
			return equipmentView{}
		}
		kind, sub := uintAt(item[:], 0x90), uintAt(item[:], 0x94)
		class := uintAt(item[:], 0)
		if !(kind == 1 && class == weaponClass || kind == 2 && class == armorClass) {
			return equipmentView{}
		}
		view.items[i] = itemState{kind, sub, 1}
		view.pointers[i] = ptr
	}
	var check [len(data)]byte
	if r(uintptr(player)+0x73c, check[:]) != nil || check != data {
		return equipmentView{}
	}
	view.ready = true
	return view
}
func (g equipmentView) public(c itemCatalog) any {
	if !g.ready {
		return nil
	}
	slots := object{}
	for i, it := range g.items {
		if it.Count != 0 {
			slots[equipmentSlots[i]] = c.value(it)
		}
	}
	return slots
}
func (g equipmentView) changes(old equipmentView, c itemCatalog, emit func(string, object) error) error {
	// A failed read isn't a removal. Suppress deltas until both observations
	// are complete. A later snapshot can always be read using dse.equipment().
	if !old.ready || !g.ready {
		return nil
	}
	for i, it := range g.items {
		if it == old.items[i] && g.pointers[i] == old.pointers[i] {
			continue
		}
		if err := emit("equipment.changed", object{"slot": equipmentSlots[i], "before": c.value(old.items[i]), "after": c.value(it)}); err != nil {
			return err
		}
	}
	return nil
}
