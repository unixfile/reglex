package rt

import (
	"encoding/binary"
	"slices"
	"strings"
)

// A matcher that backtracks can come to one split at one position in many
// ways, and fail there each time. Matches of one rule from places next to each
// other do so too: each reads the text that the one before has read. So a match
// that takes long notes the splits it comes to, and those it failed at stay
// noted for the rule until the text ends. Then each rule tries a split once at
// each position, and the time grows with the text and not with its square.

// MemoAfter is the steps a match takes before it notes where it was, and
// memoPerChar those it takes more for each byte it has come past. A match of a
// long string goes on and never back, so notes would cost it time for nothing.
// One of a rule that has taken more in vain before notes from its start.
const (
	MemoAfter   = 1000
	memoPerChar = 16
)

// maxMemory is the most words of bitmaps for a text, beyond two for each byte
// of it. Past that, matches note nothing new.
const maxMemory = 1 << 23

// memory is what the matches of one text have noted.
type memory struct {
	rule  *Rule   // the one that runs, nil where that is not known
	after int     // the steps after which the match notes its splits
	seen  *tables // of the rule seenOf
	// noted has the splits and positions that the runs which go on have come
	// through, in order. Those that failed are taken out as the match goes back.
	noted []uint64
	// known holds the bitmaps of the rules that keep any.
	known  map[*Rule]*tables
	seenOf *Rule
	spare  *tables // clear ones, for the next rule that has none
	size   int     // the words of all bitmaps, and what lists holds
	// words holds the texts of groups that splits depend on, as parts of the
	// text, and lists those of several groups at once, each with its number.
	words map[string]*word
	lists map[string]int
	key   []byte
	// one is the group asked for last, and its word.
	one   place
	entry *word
	// ahead holds, for each place past the start of a group, how much of what
	// starts there also comes from there on or later. See aheadOf.
	ahead    []int
	aheadAt  int
	aheadEnd int
	// The need asked for last, for the group at of and up to end, and where it
	// comes last there.
	need      *Need
	of        place
	end, last int
	// reach is the last part of the text that no way to a Need with this Stop
	// can pass the end of.
	reach place
	stop  [2]uint64
	// pres holds where the Pre of a Need is in the text.
	pres map[*Need]*places
	// took holds the last long run of each loop that takes all it can. Without
	// the rule it is for one match, and the next Reset drops it.
	took map[loop]place
	// wasted counts, by state of the lexer, the characters that its automaton
	// has read in vain. See M.waste.
	wasted []int
}

// tables are bitmaps of positions, one for each split and the texts it depends
// on: where the split was come to, and where it led to a match.
type tables struct {
	seen, good [][]uint64
	kept       bool // whether known has it
}

// Need is a text that a match has to come to: that of a group with Pre before
// it and Post after it.
type Need struct {
	Group     int
	Pre, Post string
	// Stop holds the characters below 128 that a match cannot take before it
	// comes to the text.
	Stop [2]uint64
	// From, where it is not 0, is the register with the start of the group,
	// which has not ended yet. Then the text is what it has taken so far.
	From int
}

// places are where the Pre of a Need is in the text. at[k] is the last one up to
// end that the first n bytes of the text from from on follow, or k is -1.
type places struct {
	at              []int
	from, end, n, k int
}

// place is a part of the text.
type place struct{ from, to int }

// word is a text of a group: its number, where it comes last in the text, or -1
// where that is not known yet, and where it comes last up to end.
type word struct{ id, last, end, near int }

// loop is a loop of a rule, by the instruction of its split.
type loop struct {
	rule *Rule
	pc   int
}

// forget readies m for another text.
func (m *memory) forget() {
	if m.size > 0 || m.known != nil || m.wasted != nil || m.took != nil || m.need != nil {
		*m = memory{noted: m.noted[:0], key: m.key, ahead: m.ahead[:0]}
	}
}

// Enter starts a run of a matcher's instructions: the match, or the body of a
// look or a cut. A body runs once at a time, so the splits that Been notes
// belong to one run. Leave or Keep with its result ends the run.
func (m *M) Enter() int { return len(m.noted) }

// Leave ends the run that Enter gave mark and forgets what Been noted on the
// way to its match.
func (m *M) Leave(mark int) {
	if len(m.noted) != mark {
		m.leave(mark)
	}
}

func (m *M) leave(mark int) {
	for _, k := range m.noted[mark:] {
		at, pos := k>>32, uint32(k)
		m.seen.seen[at][pos>>6] &^= 1 << (pos & 63)
	}
	m.noted = m.noted[:mark]
}

// Keep says that no way on from the splits noted since mark leads to a match.
// Unless the match ran out of steps, that holds for the rest of the text.
func (m *M) Keep(mark int) {
	if len(m.noted) != mark {
		m.keep(mark)
	}
}

func (m *M) keep(mark int) {
	if m.slow {
		m.leave(mark)
		return
	}
	if m.rule == nil {
		// Without the rule they hold for this match alone, and Leave or the
		// next Reset forgets them.
		return
	}
	m.noted = m.noted[:mark]
	m.retain()
}

// retain keeps the bitmaps in use for their rule until the text ends.
func (m *M) retain() {
	if m.seen.kept {
		return
	}
	if m.known == nil {
		m.known = map[*Rule]*tables{}
	}
	m.known[m.rule], m.seen.kept = m.seen, true
}

// Hold ends the run that Enter gave mark, of the body of a look, which has
// matched: the splits on the way do so for the rest of the text.
func (m *M) Hold(mark int) {
	if len(m.noted) != mark {
		m.hold(mark)
	}
}

func (m *M) hold(mark int) {
	if m.slow || m.rule == nil {
		m.leave(mark)
		return
	}
	for _, k := range m.noted[mark:] {
		at, pos := int(k>>32), uint32(k)
		if !m.room(&m.seen.good, at) {
			m.seen.seen[at][pos>>6] &^= 1 << (pos & 63)
			continue
		}
		m.seen.good[at][pos>>6] |= 1 << (pos & 63)
	}
	m.keep(mark)
}

// Been tells of a split and a position.
const (
	New   = iota // the rule was not there, or that is not known
	Fails        // no way on from there leads to a match
	Holds        // one does
)

// Been tells what came of it when the rule was at the split at pc at pos
// before, with the same text in the groups of, once the match has taken so many
// steps that it takes note, and notes it. n is the number of the rule's
// instructions. The split also fails where every way on has to match need, if
// that is not nil, and its text does not come any more. Holds is of the body
// of a look, see Hold.
func (m *M) Been(pc, pos, n int, need *Need, of ...int) int {
	if m.steps <= m.after {
		return New
	}
	return m.been(pc, pos, n, need, of)
}

func (m *M) been(pc, pos, n int, need *Need, of []int) int {
	if m.after > 0 && m.early(pos) {
		return New
	}
	if need != nil && !m.comes(need, pos) {
		return Fails
	}
	if need != nil && need.From > 0 {
		return New
	}
	if m.seenOf != m.rule || m.seen == nil {
		m.turn()
	}
	at := pc
	if len(of) > 0 {
		id := m.idOf(of)
		if id < 0 {
			return New
		}
		at += n * id
	}
	if !m.room(&m.seen.seen, at) {
		return New
	}
	w, bit := &m.seen.seen[at][pos>>6], uint64(1)<<(pos&63)
	if *w&bit != 0 {
		if good := m.seen.good; at < len(good) && good[at] != nil && good[at][pos>>6]&bit != 0 {
			return Holds
		}
		return Fails
	}
	*w |= bit
	m.noted = append(m.noted, uint64(at)<<32|uint64(pos))
	return New
}

// early reports whether the match has taken few steps for a match that has come
// to pos, and has it go on for more without notes. Else it notes from here on.
func (m *M) early(pos int) bool {
	if most := MemoAfter + memoPerChar*(pos-m.Start); m.steps <= most {
		m.after = min(most, m.limit())
		return true
	}
	m.after = 0
	return false
}

// judge has the matches of the rule note their splits from their start for the
// rest of the text, where the last one has taken many steps in vain: more than
// the length of the match, if any, accounts for.
func (m *M) judge(matched bool) {
	n := 0
	if matched {
		n = max(m.Regs[1]-m.Start, 0)
	}
	if m.steps <= MemoAfter+memoPerChar*n || m.slow || m.rule == nil {
		return
	}
	if m.seenOf != m.rule || m.seen == nil {
		m.turn()
	}
	m.retain()
}

// room makes the bitmap at of list, and reports whether there is one.
func (m *M) room(list *[][]uint64, at int) bool {
	if at < len(*list) && (*list)[at] != nil {
		return true
	}
	words := len(m.Text)/64 + 1
	if m.size+words > maxMemory+2*len(m.Text) || at >= 1<<20 {
		return false
	}
	m.size += words
	if at >= len(*list) {
		*list = append(*list, make([][]uint64, at+1-len(*list))...)
	}
	(*list)[at] = make([]uint64, words)
	return true
}

// turn brings the bitmaps of the rule that runs. Those of a rule that keeps
// none are clear, since each of its runs has cleared them, and serve the next
// rule.
func (m *M) turn() {
	if m.seen != nil && !m.seen.kept {
		m.spare = m.seen
	}
	if m.seen = m.known[m.rule]; m.seen == nil {
		if m.seen, m.spare = m.spare, nil; m.seen == nil {
			m.seen = &tables{}
		}
	}
	m.seenOf = m.rule
}

// wordOf gives the word of the group at of.
func (m *M) wordOf(of place) *word {
	if m.entry != nil && m.one == of {
		return m.entry
	}
	text := m.Text[of.from:of.to]
	w := m.words[text]
	if w == nil {
		if m.words == nil {
			m.words = map[string]*word{}
		}
		w = &word{len(m.words), -1, -1, -1}
		m.words[text] = w
	}
	m.one, m.entry = of, w
	return w
}

// idOf gives a number for the texts of the groups of, one for equal texts, or
// -1 when there are too many to hold.
func (m *M) idOf(of []int) int {
	if len(of) == 1 {
		// 0 stands for a group that is not set.
		if at := (place{m.Regs[2*of[0]], m.Regs[2*of[0]+1]}); at.from >= 0 {
			return m.wordOf(at).id + 1
		}
		return 0
	}
	m.key = m.key[:0]
	for _, g := range of {
		id := 0
		if at := (place{m.Regs[2*g], m.Regs[2*g+1]}); at.from >= 0 {
			id = m.wordOf(at).id + 1
		}
		m.key = binary.AppendUvarint(m.key, uint64(id))
	}
	id, ok := m.lists[string(m.key)]
	if !ok {
		if m.size > maxMemory {
			return -1
		}
		if m.lists == nil {
			m.lists = map[string]int{}
		}
		m.size += 8
		id = len(m.lists)
		m.lists[string(m.key)] = id
	}
	return id
}

// comes reports whether the text of need comes from pos on.
func (m *M) comes(need *Need, pos int) bool {
	of := place{m.Regs[2*need.Group], m.Regs[2*need.Group+1]}
	if need.From > 0 {
		if of = (place{m.Regs[need.From], pos}); of.from < 0 {
			return true
		}
	}
	if of.from < 0 {
		return false
	}
	end := len(m.Text)
	if need.Stop != [2]uint64{} {
		end = m.stopOf(need, pos)
	}
	if m.need != need || m.of != of || m.end != end {
		m.need, m.of, m.end = need, of, end
		if need.Pre != "" {
			m.last = m.lastNeed(need, of, end)
		} else {
			m.last = m.lastWord(of, end)
		}
	}
	return m.last >= pos
}

// stopOf gives where the first character from pos on is that no way to need can
// take, or the end of the text.
func (m *M) stopOf(need *Need, pos int) int {
	// The part before the one that is known has to be read, and no more.
	to, end := len(m.Text), len(m.Text)
	if m.stop == need.Stop && pos <= m.reach.to {
		if pos >= m.reach.from {
			return m.reach.to
		}
		to, end = m.reach.from, m.reach.to
	}
	for i := pos; i < to; i++ {
		if c := m.Text[i]; c < 128 && need.Stop[c>>6]>>(c&63)&1 != 0 {
			end = i
			break
		}
	}
	m.reach, m.stop = place{pos, end}, need.Stop
	return end
}

// lastWord gives where the text at of comes last, if that is at end or before,
// and else the last place up to end where it comes.
func (m *M) lastWord(of place, end int) int {
	w := m.wordOf(of)
	if w.last < 0 && (end == len(m.Text) || of.to-of.from <= 64) {
		w.last = m.lastOf(of, len(m.Text))
	}
	if 0 <= w.last && w.last <= end {
		return w.last
	}
	if w.end != end {
		w.end, w.near = end, m.lastOf(of, end)
	}
	return w.near
}

// lastNeed gives where need with the text at of comes last up to end, or -1.
func (m *M) lastNeed(need *Need, of place, end int) int {
	p := m.pres[need]
	if p == nil {
		p = &places{from: -1}
		for i := 0; ; i++ {
			n := strings.Index(m.Text[i:], need.Pre)
			if n < 0 {
				break
			}
			i += n
			p.at = append(p.at, i)
		}
		if m.pres == nil {
			m.pres = map[*Need]*places{}
		}
		m.pres[need] = p
	}
	text := m.Text[of.from:of.to]
	if p.from != of.from || p.end != end || p.n > len(text) {
		p.from, p.end, p.n, p.k = of.from, end, 0, len(p.at)-1
		if end < len(m.Text) {
			k, _ := slices.BinarySearch(p.at, end+1)
			p.k = k - 1
		}
	}
	// A longer text comes only where the shorter one did, so the search goes
	// on from there, and what is known to match is not compared again.
	for ; p.k >= 0; p.k-- {
		if strings.HasPrefix(m.Text[p.at[p.k]+len(need.Pre)+p.n:], text[p.n:]) {
			break
		}
		p.n = 0
	}
	p.n = len(text)
	if p.k < 0 {
		return -1
	}
	if need.Post == "" {
		return p.at[p.k]
	}
	for _, i := range slices.Backward(p.at[:p.k+1]) {
		if rest := m.Text[i+len(need.Pre):]; strings.HasPrefix(rest, text) && strings.HasPrefix(rest[len(text):], need.Post) {
			return i
		}
	}
	return -1
}

// lastOf gives where the text at of comes last up to end.
func (m *M) lastOf(of place, end int) int {
	n := of.to - of.from
	if n <= 64 {
		return of.from + strings.LastIndex(m.Text[of.from:min(end+n, len(m.Text))], m.Text[of.from:of.to])
	}
	// A match asks for a long group again and again, a character shorter each
	// time.
	if len(m.ahead) == 0 || m.aheadAt != of.from || m.aheadEnd != end {
		m.aheadOf(of.from, end)
	}
	i, _ := slices.BinarySearchFunc(m.ahead, n, func(have, n int) int {
		if have >= n {
			return -1
		}
		return 1
	})
	return of.from + i - 1
}

// aheadOf sets ahead for the text from from on, t: ahead[i] is how many of its
// first bytes come again at i or later, up to end.
func (m *M) aheadOf(from, end int) {
	t := m.Text[from:]
	z := append(m.ahead[:0], len(t))
	// lo and hi bound the part that is known to equal the start of t and that
	// ends last.
	for i, lo, hi := 1, 0, 0; i < len(t) && i <= end-from; i++ {
		n := 0
		if i < hi {
			n = min(hi-i, z[i-lo])
		}
		for i+n < len(t) && t[n] == t[i+n] {
			n++
		}
		if i+n > hi {
			lo, hi = i, i+n
		}
		z = append(z, n)
	}
	for i := len(z) - 2; i >= 0; i-- {
		z[i] = max(z[i], z[i+1])
	}
	m.ahead, m.aheadAt, m.aheadEnd = z, from, end
}

// Take gives where the loop at pc ends that took all from from to to, and
// notes a long run. A scan that Taken stopped at a run that is noted goes on to
// the end of it.
func (m *M) Take(pc, from, to int) int {
	if to-from > FarAhead || m.took != nil {
		return m.take(pc, from, to, FarAhead)
	}
	return to
}

// take is Take where a run of more than far is long.
func (m *M) take(pc, from, to, far int) int {
	at := loop{m.rule, pc}
	p := m.took[at]
	if p.from <= to && to < p.to {
		to = p.to
	}
	if to-from > far && (from < p.from || p.to < to) {
		if m.took == nil {
			m.took = map[loop]place{}
		}
		m.took[at] = place{from, to}
	}
	return to
}

// Took reports whether Take has noted any loop.
func (m *M) Took() bool { return m.took != nil }

// Taken gives where the loop at pc has to go on from pos and where it may
// stop, since it goes on from there to the end of a run that Take noted: at
// the end of that run where pos is in it, and else at its start, or where the
// text ends.
func (m *M) Taken(pc, pos int) (from, stop int) {
	if m.took != nil {
		if p := m.took[loop{m.rule, pc}]; pos < p.from {
			return pos, p.from
		} else if pos < p.to {
			return p.to, p.to
		}
	}
	return pos, len(m.Text)
}

// SkipLoop is Skip for the loop at pc, whose split may be noted. A run that
// comes to a part that the loop has skipped before goes to its end at once.
func (m *M) SkipLoop(pc, pos int, b byte) int {
	if m.took != nil {
		if to, _ := m.Taken(pc, pos); to > pos {
			return to
		}
	}
	to := m.Skip(pos, b)
	if to-pos > 64 && m.steps > m.after {
		return m.take(pc, pos, to, 64)
	}
	return to
}

// An automaton may read far ahead to find that a match ended long before, or
// that there is none, and do so again from the next character. A state whose
// automaton has read so much in vain in one text that it costs more than the
// text is worth goes without it for the rest: its rules are then tried in
// order, and their matchers remember where they failed.

const (
	// FarAhead is how far past the end of a match an automaton reads before
	// the loop takes note, and how much a loop of a matcher takes.
	FarAhead = 1024
	// maxWaste is how many characters the automaton of a state may read in
	// vain, beyond eight for each byte of the text.
	maxWaste = 1 << 20
)

// waste notes that the automaton of the state at the number state read n
// characters past what it matched, and reports whether it is to be left.
func (m *M) waste(states, state, n int) bool {
	if m.wasted == nil {
		m.wasted = make([]int, states)
	}
	m.wasted[state] += n
	return m.left(state)
}

// left reports whether the automaton of a state is left for this text.
func (m *M) left(state int) bool {
	return m.wasted != nil && m.wasted[state] > maxWaste+8*len(m.Text)
}

// Seen reports whether the run has come to the split at pc at pos before, once
// the match has taken many steps, and notes it. Lexers that reglex up to v0.3.0
// wrote call it, and end each run with Leave. Where one of their splits fails
// may depend on where the rule started, so that is not kept.
func (m *M) Seen(pc, pos int) bool {
	m.rule = nil
	return m.Been(pc, pos, 0, nil) == Fails
}
