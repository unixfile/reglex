package rt

// Saved is what a Move does with a copy of the stack of states, eg for the
// branches of a preprocessor's #if, which start in the same state.
type Saved uint8

const (
	SaveStack    Saved = 1 + iota // keep the stack as it is now
	RestoreStack                  // go back to the one last kept
	DropStack                     // forget the one last kept
)

// stateOf gives the number that stands for s among the states of moves.
func (s Saved) stateOf() int { return moveUnknown - int(s) }

// savedStacks are the stacks that a text has kept.
//
// They share memory with the stack that goes on, as in chroma's lexer for
// Haxe: a state pushed after pops overwrites one of a kept stack. So a lexer
// that keeps stacks starts each with room for one state, and append gives
// it room as it gives chroma's. The two grow alike up to 2,560 states.
type savedStacks [][]int

// move does the move that state stands for and gives the stack to go on with.
func (k *savedStacks) move(state int, stack []int) []int {
	n := len(*k)
	switch Saved(moveUnknown - state) {
	case SaveStack:
		*k = append(*k, stack)
	case RestoreStack:
		if n > 0 {
			return (*k)[n-1]
		}
	case DropStack:
		if n > 0 {
			*k = (*k)[:n-1]
		}
	}
	return stack
}
