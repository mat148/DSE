package main

// Read only active text entries from the game's scrolling message panel.
// A torn log suppresses attribution without interrupting entity tracking.
type line struct {
	node, obj uint32
	text      string
}

func (r reader) messages() ([]line, bool) {
	var header [8]byte
	if r(0x6079f8, header[:]) != nil {
		return nil, false
	}
	head, count := uintAt(header[:], 0), uintAt(header[:], 4)
	if !valid(head) || count > 256 {
		return nil, false
	}
	node, e := r.word(uintptr(head))
	if e != nil {
		return nil, false
	}
	first := node
	var lines []line
	for i := uint32(0); i < count; i++ {
		if !valid(node) || node == head {
			return nil, false
		}
		var link [12]byte
		if r(uintptr(node), link[:]) != nil {
			return nil, false
		}
		obj := uintAt(link[:], 8)
		if !valid(obj) {
			return nil, false
		}
		kind, e := r.word(uintptr(obj))
		if e != nil {
			return nil, false
		}
		if kind == 0x5c9ad8 {
			var b [24]byte
			if r(uintptr(obj)+16, b[:]) != nil {
				return nil, false
			}
			text, e := r.name(b[:])
			if e != nil {
				return nil, false
			}
			lines = append(lines, line{node, obj, text})
		}
		node = uintAt(link[:], 0)
	}
	var after [8]byte
	if node != head || r(0x6079f8, after[:]) != nil || after != header {
		return nil, false
	}
	again, e := r.word(uintptr(head))
	return lines, e == nil && again == first
}
