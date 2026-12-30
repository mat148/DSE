package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const apiVersion = "dse.events/0.1"

func enabledSite(site gameSite, core, actions bool) bool {
	if site.handler == storageQueue || awarenessSite(site.handler) || pursuitSite(site.handler) || hudSite(site.handler) || barSite(site.handler) || castSite(site.handler) || site.handler == saveDone {
		return false
	}
	if site.handler == turnWrite {
		return actions
	}
	return !core || site.handler == dispatch || site.handler == applyEffect || site.handler == hurtMonster || site.handler == hurtPlayer || site.handler == deathFlag
}

// One ordered writer owns both files. Each capture gives up ownership of
// its new row. No script or filesystem wait belongs in the debug loop.
type eventStream struct {
	rows     chan []string
	done     chan struct{}
	err      error
	complete bool
}

func (s *eventStream) push(row []string) error {
	select {
	case <-s.done:
		return s.err
	default:
	}
	select {
	case s.rows <- row:
		return nil
	default:
		return errors.New("event writer queue full, stopped recording")
	}
}
func (s *eventStream) finish(complete bool) error {
	s.complete = complete
	close(s.rows)
	<-s.done
	return s.err
}
func newStream(csvOut *csv.Writer, w io.Writer, core bool, sessionName string) *eventStream {
	s := &eventStream{rows: make(chan []string, 256), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		s.err = s.write(csvOut, w, core, sessionName)
	}()
	return s
}
func (s *eventStream) write(csvOut *csv.Writer, w io.Writer, core bool, sessionName string) error {
	enc := json.NewEncoder(w)
	mode := "full"
	if core {
		mode = "core"
	}
	if err := enc.Encode(object{"api": apiVersion, "type": "session.start", "mode": mode, "session": sessionName}); err != nil {
		return err
	}
	count := 0
	for row := range s.rows {
		ev, e := publicEvent(row)
		if e != nil {
			return e
		}
		if e = csvOut.Write(row); e != nil {
			return e
		}
		csvOut.Flush()
		if e = csvOut.Error(); e != nil {
			return e
		}
		if e = enc.Encode(ev); e != nil {
			return e
		}
		count++
		if row[4] == "action.queued" || row[4] == "action.result" {
			fmt.Printf("#%s %s | %s\n", row[0], row[4], row[len(row)-1])
		} else if row[4] == "death" || row[4] == "monster_damage" || row[4] == "player_damage" || ev["type"] == "capture.gap" {
			fmt.Printf("#%s %s | %s %s -> %s %s | %s HP | %s [%s]\n", row[0], ev["type"], row[5], row[6], row[8], row[9], row[11], row[13], row[17])
		}
	}
	return enc.Encode(object{"api": apiVersion, "type": "session.end", "count": count, "complete": s.complete})
}

type object map[string]any

func actorRef(name, id, owner string) any {
	if id == "" {
		if name == "player" {
			return object{"kind": "player"}
		}
		return nil
	}
	ref := object{"kind": "actor", "id": json.Number(id), "name": name}
	if owner == "player" {
		ref["owner"] = "player"
	}
	return ref
}

// The original CSV remains a diagnostic format. Give scripts typed
// values, explicit evidence and links without any engine addresses.
func publicEvent(row []string) (object, error) {
	if len(row) != 22+resolutionColumns {
		return nil, errors.New("unexpected event width")
	}
	if payload := row[len(row)-1]; payload != "" {
		var ev object
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return nil, err
		}
		ev["api"], ev["seq"], ev["elapsed_ms"], ev["type"], ev["evidence"] = apiVersion, json.Number(row[0]), json.Number(row[1]), row[4], row[17]
		if row[2] != "" {
			ev["clock"], ev["floor"] = json.Number(row[2]), json.Number(row[3])
		}
		return ev, nil
	}
	typ := map[string]string{"dispatch": "spell.dispatch", "effect": "spell.effect", "player_damage": "damage.applied", "monster_damage": "damage.applied", "zero_damage": "damage.zero", "death": "monster.death"}[row[4]]
	if typ == "" {
		return nil, fmt.Errorf("unknown event %q", row[4])
	}
	reason := row[17]
	if strings.HasSuffix(reason, "_gap") || strings.HasSuffix(reason, "_mismatch") {
		typ = "capture.gap"
	}
	ev := object{"api": apiVersion, "type": typ, "seq": json.Number(row[0]), "elapsed_ms": json.Number(row[1]), "evidence": reason}
	if row[3] != "" {
		ev["floor"] = json.Number(row[3])
	}
	if typ == "capture.gap" {
		ev["observed"] = row[4]
		return ev, nil
	}
	ev["source"] = actorRef(row[5], row[6], row[7])
	if typ == "damage.applied" || typ == "damage.zero" || typ == "monster.death" {
		ev["victim"] = actorRef(row[8], row[9], "")
	}
	for i, key := range []string{"hp_before", "amount", "hp_after"} {
		if row[i+10] != "" {
			ev[key] = json.Number(row[i+10])
		}
	}
	if row[13] != "" {
		ev["spell"] = row[13]
	}
	if row[14] != "" {
		ev["outer_spell"] = row[14]
	}
	if row[15] != "" && row[16] != "" {
		ev["tile"] = object{"x": json.Number(row[15]), "y": json.Number(row[16])}
	}
	for i, key := range []string{"damage_seq", "dispatch_seq", "effect_seq"} {
		if row[i+18] != "" {
			ev[key] = json.Number(row[i+18])
		}
	}
	if row[21] != "" {
		ev["resolution"] = row[21]
	}
	if row[21] == "attack" || row[21] == "effect" {
		detail := object{}
		keys := strings.Split(strings.TrimPrefix(extraHeader, ","), ",")
		for i, key := range keys {
			val := row[21+i]
			if i == 0 {
				continue
			}
			switch key {
			case "components", "resistances", "weapon_inputs":
				values := object{}
				var weapons []object
				if val != "" {
					for _, item := range strings.Split(val, "|") {
						name, n, ok := strings.Cut(item, "=")
						if !ok {
							return nil, errors.New("invalid component")
						}
						if key == "weapon_inputs" {
							weapons = append(weapons, object{"channel": name, "amount": json.Number(n)})
						} else {
							values[name] = json.Number(n)
						}
					}
				}
				if key == "weapon_inputs" {
					if len(weapons) > 0 {
						detail[key] = weapons
					}
				} else {
					detail[key] = values
				}
			case "critical", "critical_initial", "block", "block_initial", "spell_resist", "haywire":
				if val != "" {
					flag, e := strconv.ParseBool(val)
					if e != nil {
						return nil, e
					}
					detail[key] = flag
				}
			default:
				if val != "" {
					detail[key] = json.Number(val)
				}
			}
		}
		ev["detail"] = detail
	}
	return ev, nil
}
