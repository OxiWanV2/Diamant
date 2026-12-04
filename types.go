package main

import (
	"fmt"
	"time"
)

const (
	TWord = iota
	TNum
	TStr
	TBrace
	TOp
	TOpen
	TClose
	TComma
)

type Token struct {
	Kind int
	Text string
}

type DmaError struct {
	Line int
	Msg  string
	Hint string
	Src  string
}

func (e *DmaError) Error() string {
	return fmt.Sprintf("ligne %d : %s", e.Line, e.Msg)
}

type TraceEntry struct {
	Line    int
	Src     string
	Tokens  []Token
	PyStart int
	PyEnd   int
}

type Options struct {
	From  int
	To    int
	Debug bool
}

type Program struct {
	Code       string
	LineMap    []int
	PreLines   int
	DebugLines int
	Trace      []TraceEntry
	Warnings   []string
	Src        []string
	Total      int
	Elapsed    time.Duration
}
