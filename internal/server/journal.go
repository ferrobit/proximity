package server

import (
	"fmt"
	"slices"
	"sync"
	"time"
)

type serverJournal struct {
	mutex  sync.Mutex
	lines  []string
	limit  int
	printf func(format string, arguments ...any)
}

const journalLimit = 10000

// NOTE: The log of the server goes to the output of the container, which the web interface
// cannot read: the journal keeps its last lines in memory for the System log and the report.
func makeServerJournal(printf func(format string, arguments ...any),
	limit int) *serverJournal {
	return &serverJournal{lines: []string{}, limit: limit, printf: printf}
}

func (journal *serverJournal) record(format string, arguments ...any) {
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, arguments...)
	journal.mutex.Lock()
	if journal.lines = append(journal.lines, line); len(journal.lines) > journal.limit {
		journal.lines = slices.Clone(journal.lines[len(journal.lines)-journal.limit:])
	}
	journal.mutex.Unlock()
	if journal.printf != nil {
		journal.printf(format, arguments...)
	}
}

func (journal *serverJournal) snapshot() []string {
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	return slices.Clone(journal.lines)
}

func (journal *serverJournal) clear() {
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	journal.lines = []string{}
}
