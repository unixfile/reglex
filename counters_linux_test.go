package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func init() { openCounters = openPerf }

// perfAttr is the kernel's perf_event_attr, in its first and shortest
// form.
type perfAttr struct {
	kind, size                                    uint32
	config, period, sampleType, readFormat, flags uint64
	wakeup, bpType                                uint32
	config1                                       uint64
}

const (
	perfCycles       = 0 // PERF_COUNT_HW_CPU_CYCLES
	perfBranchMisses = 5 // PERF_COUNT_HW_BRANCH_MISSES
	perfInherit      = 1 << 1
	perfNoKernel     = 1 << 5
	perfNoHypervisor = 1 << 6
)

// perf holds a counter of each event for each thread there was when it
// was opened; the threads made since count with the one that made them.
type perf struct{ cycles, misses []int }

func openPerf() (counters, error) {
	// A CPU with cores of two kinds has a set of counters for each kind;
	// this takes those of the performance cores.
	var pmu uint64
	if s, err := os.ReadFile("/sys/bus/event_source/devices/cpu_core/type"); err == nil {
		if pmu, err = strconv.ParseUint(strings.TrimSpace(string(s)), 10, 32); err != nil {
			return nil, err
		}
	}
	tasks, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return nil, err
	}
	p := &perf{}
	for _, t := range tasks {
		tid, err := strconv.Atoi(t.Name())
		if err != nil {
			continue
		}
		for _, e := range []struct {
			event uint64
			fds   *[]int
		}{{perfCycles, &p.cycles}, {perfBranchMisses, &p.misses}} {
			a := perfAttr{config: pmu<<32 | e.event, flags: perfInherit | perfNoKernel | perfNoHypervisor}
			a.size = uint32(unsafe.Sizeof(a))
			fd, _, no := syscall.Syscall6(syscall.SYS_PERF_EVENT_OPEN, uintptr(unsafe.Pointer(&a)), uintptr(tid), ^uintptr(0), ^uintptr(0), 0, 0)
			if no == syscall.ESRCH {
				continue // the thread ended
			}
			if no != 0 {
				p.close()
				return nil, fmt.Errorf("perf_event_open: %w", no)
			}
			*e.fds = append(*e.fds, int(fd))
		}
	}
	return p, nil
}

func (p *perf) read() (cycles, misses uint64) { return sum(p.cycles), sum(p.misses) }

func sum(fds []int) uint64 {
	var total uint64
	for _, fd := range fds {
		var b [8]byte
		if n, err := syscall.Read(fd, b[:]); err != nil || n != len(b) {
			panic(fmt.Sprintf("perf counter: read %d bytes: %v", n, err))
		}
		total += binary.NativeEndian.Uint64(b[:])
	}
	return total
}

func (p *perf) close() {
	for _, fd := range append(p.cycles, p.misses...) {
		syscall.Close(fd)
	}
}
