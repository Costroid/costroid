package mapping

import "slices"

// Memory keeps what the components of one mapping answered for one resource, a
// list for each. Of a resource evaluated again with another value for one
// usage key, only the components that read the key run again.
type Memory [][]*Answered

// Answered is what one component answered, with the usage values it read.
type Answered struct {
	// Parts are those Evaluate answers of the component, not to be changed.
	Parts []Part
	asked []Ask
	read  []readValue
}

// readValue is what the caller answered for a usage key.
type readValue struct {
	key    string
	value  Value
	stated bool
}

// EvaluateAgain is Evaluate for a resource that is evaluated many times and
// differs in nothing but its usage. It answers each component by itself, with
// the same pointer where the component read the same values before.
func (m *Mapping) EvaluateAgain(in Input, memory *Memory) ([]*Answered, error) {
	if *memory == nil {
		*memory = make(Memory, len(m.Components))
	}
	out := make([]*Answered, 0, len(m.Components))
	for n, c := range m.Components {
		at := slices.IndexFunc((*memory)[n], func(before *Answered) bool { return before.holds(in) })
		if at >= 0 {
			out = append(out, (*memory)[n][at])
			continue
		}
		var done []Part
		for _, before := range out {
			for _, part := range before.Parts {
				if !part.Gone {
					done = append(done, part)
				}
			}
		}
		now, dependent := &Answered{}, false
		noting := in
		noting.Usage = func(key string) (Value, bool) {
			value, stated := in.Usage(key)
			now.read = append(now.read, readValue{key, value, stated})
			return value, stated
		}
		noting.Asked = func(ask Ask) {
			now.asked = append(now.asked, ask)
			in.Asked(ask)
		}
		// A part before it can change with a value that this component does not
		// read itself.
		noting.readDone = func() { dependent = true }
		var err error
		if now.Parts, err = m.component(c, noting, done); err != nil {
			return nil, err
		}
		if !dependent {
			(*memory)[n] = append((*memory)[n], now)
		}
		out = append(out, now)
	}
	return out, nil
}

// holds says the component would read the same values again, and asks for them
// again when it would.
func (a *Answered) holds(in Input) bool {
	for _, before := range a.read {
		if value, stated := in.Usage(before.key); stated != before.stated || !value.is(before.value) {
			return false
		}
	}
	for _, ask := range a.asked {
		in.Asked(ask)
	}
	return true
}

// is says two values are the same.
func (v Value) is(other Value) bool {
	if v.Number == nil || other.Number == nil {
		return v == other
	}
	same := v.Number.Cmp(*other.Number) == 0
	v.Number, other.Number = nil, nil
	return same && v == other
}
