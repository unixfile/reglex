package main

import (
	"fmt"
	"math"

	"github.com/dlclark/regexp2/v2/syntax"
)

// maxCode bounds the instructions of one rule, since a counted loop such
// as a{2,9} is written out.
const maxCode = 200_000

type compiler struct {
	code []inst
	regs int
	caps map[int]int  // group number to index, nil when they are equal
	read map[int]bool // the group numbers that capture, nil for all
}

// compile translates a pattern of regexp2's dialect. With every, each
// group captures. Without it, only group 0 and the groups a backreference
// names capture, and the others match as plain groups, since nothing reads
// them; they keep their numbers and stay unset.
func compile(pattern string, every bool) (*prog, error) {
	tree, err := syntax.Parse(pattern, syntax.ParseOptions{})
	if err != nil {
		return nil, err
	}
	c := &compiler{}
	if !every {
		c.read = map[int]bool{0: true}
		refs(tree.Root, c.read)
	}
	groups := tree.Captop
	if tree.Capnumlist != nil && tree.Captop != len(tree.Capnumlist) {
		groups = len(tree.Capnumlist)
		c.caps = map[int]int{}
		for i, n := range tree.Capnumlist {
			c.caps[n] = i
		}
	}
	c.regs = 2 * groups
	if err := c.node(tree.Root); err != nil {
		return nil, err
	}
	c.emit(inst{op: opMatch})
	p := &prog{code: c.code, groups: groups, regs: c.regs}
	p.markMemo()
	return p, nil
}

// refs notes in read the number of each group that n reads.
func refs(n *syntax.RegexNode, read map[int]bool) {
	if n.T == syntax.NtRef || n.T == syntax.NtBackRefCond {
		read[n.M] = true
	}
	for _, k := range n.Children {
		refs(k, read)
	}
}

func (c *compiler) emit(in inst) int {
	c.code = append(c.code, in)
	return len(c.code) - 1
}

func (c *compiler) reg() int {
	c.regs++
	return c.regs - 1
}

func (c *compiler) group(n int) int {
	if c.caps != nil {
		return c.caps[n]
	}
	return n
}

var atNodes = map[syntax.NodeType]int{
	syntax.NtBol:         atLineStart,
	syntax.NtEol:         atLineEnd,
	syntax.NtBeginning:   atTextStart,
	syntax.NtEnd:         atTextEnd,
	syntax.NtEndZ:        atLastLineEnd,
	syntax.NtStart:       atRuleStart,
	syntax.NtBoundary:    atWordEdge,
	syntax.NtNonboundary: atNoWordEdge,
}

func (c *compiler) node(n *syntax.RegexNode) error {
	if len(c.code) > maxCode {
		return fmt.Errorf("over %d instructions", maxCode)
	}
	back := n.Options&syntax.RightToLeft != 0
	fold := n.Options&syntax.IgnoreCase != 0
	char := func() error {
		c.emit(inst{op: opChar, back: back, class: newClass(n.Ch, n.IsNotoneFamily(), n.Set)})
		return nil
	}
	if at, ok := atNodes[n.T]; ok {
		c.emit(inst{op: opAt, x: at})
		return nil
	}
	switch n.T {
	case syntax.NtEmpty, syntax.NtUpdateBumpalong:
		return nil
	case syntax.NtNothing:
		c.emit(inst{op: opChar, class: newClass(-1, false, nil)})
		return nil
	case syntax.NtOne, syntax.NtNotone, syntax.NtSet:
		return char()
	case syntax.NtMulti:
		for i := range n.Str {
			r := n.Str[i]
			if back {
				r = n.Str[len(n.Str)-1-i]
			}
			c.emit(inst{op: opChar, back: back, class: newClass(r, false, nil)})
		}
		return nil
	case syntax.NtOneloop, syntax.NtNotoneloop, syntax.NtSetloop:
		return c.loop(n.M, n.N, false, false, char)
	case syntax.NtOnelazy, syntax.NtNotonelazy, syntax.NtSetlazy:
		return c.loop(n.M, n.N, true, false, char)
	case syntax.NtOneloopatomic, syntax.NtNotoneloopatomic, syntax.NtSetloopatomic:
		return c.sub(inst{op: opCut}, func() error { return c.loop(n.M, n.N, false, false, char) })
	case syntax.NtLoop, syntax.NtLazyloop:
		return c.loop(n.M, n.N, n.T == syntax.NtLazyloop, n.Children[0].ComputeMinLength() == 0, func() error { return c.children(n) })
	case syntax.NtRef:
		c.emit(inst{op: opSame, x: c.group(n.M), back: back, fold: fold})
		return nil
	case syntax.NtConcatenate, syntax.NtGroup:
		return c.children(n)
	case syntax.NtAlternate:
		var ends []int
		for i, k := range n.Children {
			if i == len(n.Children)-1 {
				if err := c.node(k); err != nil {
					return err
				}
				break
			}
			split := c.emit(inst{op: opSplit})
			c.code[split].x = len(c.code)
			if err := c.node(k); err != nil {
				return err
			}
			ends = append(ends, c.emit(inst{op: opJmp}))
			c.code[split].y = len(c.code)
		}
		for _, e := range ends {
			c.code[e].x = len(c.code)
		}
		return nil
	case syntax.NtCapture:
		if n.N != -1 {
			return fmt.Errorf("balancing group")
		}
		if c.read != nil && !c.read[n.M] {
			return c.children(n)
		}
		r := c.reg()
		c.emit(inst{op: opSave, x: r})
		if err := c.children(n); err != nil {
			return err
		}
		c.emit(inst{op: opCap, x: c.group(n.M), y: r})
		return nil
	case syntax.NtPosLook, syntax.NtNegLook:
		return c.sub(inst{op: opLook, not: n.T == syntax.NtNegLook}, func() error { return c.children(n) })
	case syntax.NtAtomic:
		return c.sub(inst{op: opCut}, func() error { return c.children(n) })
	}
	return fmt.Errorf("regex node %d has no instruction", n.T)
}

func (c *compiler) children(n *syntax.RegexNode) error {
	for _, k := range n.Children {
		if err := c.node(k); err != nil {
			return err
		}
	}
	return nil
}

// sub emits look or cut with its body behind it.
func (c *compiler) sub(in inst, body func() error) error {
	at := c.emit(in)
	c.code[at].x = len(c.code)
	if err := body(); err != nil {
		return err
	}
	c.emit(inst{op: opMatch})
	c.code[at].y = len(c.code)
	return nil
}

// loop repeats body lo to hi times. A round past the first lo that matches
// nothing is the last, as in regexp2; only a nullable body needs the check.
func (c *compiler) loop(lo, hi int, lazy, nullable bool, body func() error) error {
	var ends []int // instructions that leave the loop
	split := func(again int) int {
		in := inst{op: opSplit, x: again, y: -1}
		if lazy {
			in.x, in.y = in.y, in.x
		}
		at := c.emit(in)
		ends = append(ends, at)
		return at
	}
	// round emits the body. With check, an empty round leaves the loop and
	// the returned instruction's y is where another one goes on.
	round := func(check bool) (int, error) {
		if !check || !nullable {
			return -1, body()
		}
		r := c.reg()
		c.emit(inst{op: opSave, x: r})
		if err := body(); err != nil {
			return -1, err
		}
		moved := c.emit(inst{op: opMoved, x: r})
		ends = append(ends, c.emit(inst{op: opJmp, x: -1}))
		return moved, nil
	}
	if hi == 0 {
		return nil
	}
	if hi == math.MaxInt32 {
		for range lo - 1 {
			if _, err := round(false); err != nil {
				return err
			}
		}
		enter := -1
		if lo == 0 {
			enter = c.emit(inst{op: opJmp})
		}
		top := len(c.code)
		moved, err := round(true)
		if err != nil {
			return err
		}
		s := split(top)
		if enter >= 0 {
			c.code[enter].x = s
		}
		if moved >= 0 {
			c.code[moved].y = s
		}
	} else {
		for i := 1; i <= hi; i++ {
			if i > lo {
				split(len(c.code) + 1)
			}
			moved, err := round(i >= lo && i < hi)
			if err != nil {
				return err
			}
			if moved >= 0 {
				c.code[moved].y = len(c.code)
			}
		}
	}
	for _, e := range ends {
		if c.code[e].x == -1 {
			c.code[e].x = len(c.code)
		} else {
			c.code[e].y = len(c.code)
		}
	}
	return nil
}
