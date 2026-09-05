package focus

// Stack remembers the invoker of a nested flow — a dialog, a settings
// sub-page — so closing it can restore focus exactly where the player left
// it rather than resetting to the region's first item.
//
// It is a plain value type, not a pointer-mutated one: Push and Pop each
// return the new Stack, the same way append does, so a model can hold it as
// ordinary state without any aliasing surprises across renders.
type Stack []State

// Push remembers cur as the state to restore when the nested flow closes.
func (s Stack) Push(cur State) Stack { return append(s, cur) }

// Pop returns the most recently pushed State and the stack without it. On an
// empty stack it returns the zero State rather than panicking, so a stray
// Pop from an unexpectedly-already-closed flow degrades to "focus nothing"
// instead of crashing the session.
func (s Stack) Pop() (State, Stack) {
	if len(s) == 0 {
		return State{}, s
	}
	last := s[len(s)-1]
	return last, s[:len(s)-1]
}
