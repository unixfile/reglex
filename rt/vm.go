package rt

// Op is an instruction of a Prog.
type Op uint8

// The instructions, as reglex prints them.
const (
	OpChar  Op = iota // the next character is in Set: move past it
	OpSplit           // try X, then Y if X fails
	OpJmp             // go to X
	OpMatch           // done
	OpSave            // note the position in register X
	OpCap             // group X runs from register Y to here
	OpMoved           // go to Y if the position is past register X
	OpLook            // run X without moving, then go on at Y
	OpCut             // run X, drop its untried branches, go on at Y
	OpSame            // the text of group X again
	OpAt              // the position is at X, one of the places for At
)

// Inst is one instruction. Back moves left, Not makes a look's body
// fail, Fold ignores case in same, and Memo makes a split fail where
// its run has been before, see M.Seen.
type Inst struct {
	Op                    Op
	X, Y                  int
	Back, Not, Fold, Memo bool
	Set                   *Set
	// For Memo: the groups whose text counts too, and what every way on has to
	// match, or nil.
	Of   []int
	Need *Need
	// Yes marks the splits with Memo and the match of the body of a look of
	// which only counts whether it matches.
	Yes bool
	// All makes a split take all that its loop takes and go on at Y.
	All bool
}

// Prog is a rule's instructions, for a rule too large to write as code.
type Prog struct{ Code []Inst }

// Match runs p at pos on m, reset to p's registers, and leaves the groups
// in m.Regs.
func (p *Prog) Match(m *M, pos int) bool {
	_, ok := p.run(m, 0, pos)
	return ok
}

func (p *Prog) run(m *M, pc, pos int) (int, bool) {
	base, mark := len(m.Stack), m.Mark()
	noted := m.Enter()
	for {
		if m.Tick() {
			m.Leave(noted)
			return 0, false
		}
		in := &p.Code[pc]
		ok := false
		switch in.Op {
		case OpChar:
			if in.Back {
				c, n := m.Before(pos)
				if ok = n > 0 && in.Set.Has(c); ok {
					pos -= n
				}
			} else {
				c, n := m.Char(pos)
				if ok = n > 0 && in.Set.Has(c); ok {
					pos += n
				}
			}
			pc++
		case OpSplit:
			if in.All {
				from, stop := pos, 0
				pos, stop = m.Taken(pc, pos)
				for c, n := m.Char(pos); pos < stop && p.Code[in.X].Set.Has(c); c, n = m.Char(pos) {
					pos += n
				}
				pos = m.Take(pc, from, pos)
				pc, ok = in.Y, true
				break
			}
			if in.Memo {
				if was := m.Been(pc, pos, len(p.Code), in.Need, in.Of...); was == Fails {
					break
				} else if was == Holds && in.Yes {
					m.Stack = m.Stack[:base]
					m.Hold(noted)
					return pos, true
				}
			}
			m.Push(in.Y, pos)
			pc, ok = in.X, true
		case OpJmp:
			pc, ok = in.X, true
		case OpMatch:
			m.Stack = m.Stack[:base]
			if in.Yes {
				m.Hold(noted)
			}
			m.Leave(noted)
			return pos, true
		case OpSave:
			m.Set(in.X, pos)
			pc, ok = pc+1, true
		case OpCap:
			m.Group(in.X, in.Y, pos)
			pc, ok = pc+1, true
		case OpMoved:
			if ok = true; pos != m.Regs[in.X] {
				pc = in.Y
			} else {
				pc++
			}
		case OpLook:
			before := m.Mark()
			_, found := p.run(m, in.X, pos)
			if found && in.Not {
				m.Undo(before)
			}
			pc, ok = in.Y, found != in.Not
		case OpCut:
			var to int
			if to, ok = p.run(m, in.X, pos); ok {
				pc, pos = in.Y, to
			}
		case OpSame:
			pos, ok = m.Same(in.X, in.Back, in.Fold, pos)
			pc++
		case OpAt:
			ok = m.At(in.X, pos)
			pc++
		}
		if ok {
			continue
		}
		if len(m.Stack) == base || m.Slow() {
			m.Stack = m.Stack[:base]
			m.Undo(mark)
			m.Keep(noted)
			return 0, false
		}
		b := m.Pop()
		pc, pos = b.PC, b.Pos
	}
}
