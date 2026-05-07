package utils

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/fatih/color"
	"golang.org/x/exp/constraints"
)

const (
	Info  = 1
	Error = 2
	Fatal = 3
)

type FieldStyle int

type SummaryField struct {
	Key   string
	Value any
	Style FieldStyle
}

var (
	logMutex = &sync.Mutex{}

	GetStackTrace = func() string {
		pc, _, line, _ := runtime.Caller(1)
		fn := runtime.FuncForPC(pc).Name()
		if idx := strings.LastIndex(fn, "/"); idx >= 0 {
			fn = fn[idx+1:]
		}
		return fmt.Sprintf("%s:%d", fn, line)
	}

	// Prefix styles
	styleTimestamp = color.New(color.FgHiBlack)
	styleSep       = color.New(color.FgHiBlack)
	styleStack     = color.New(color.FgMagenta)
	styleInfo      = color.New(color.FgHiCyan, color.Bold)
	styleError     = color.New(color.FgHiRed, color.Bold)
	styleFatal     = color.New(color.FgRed, color.Bold)

	// Message body styles
	styleMsg      = color.New(color.FgHiWhite)
	styleMsgGood  = color.New(color.FgHiGreen)
	styleMsgBad   = color.New(color.FgHiRed)
	styleMsgMuted = color.New(color.FgWhite)

	// Inline key: value / -> styles
	styleKVKey    = color.New(color.FgHiBlack)
	styleKVSep    = color.New(color.FgHiBlack)
	styleKVVal    = color.New(color.FgHiMagenta)
	styleArrow    = color.New(color.FgHiBlack)
	styleArrowVal = color.New(color.FgHiMagenta)
)

const (
	StyleNeutral FieldStyle = iota
	StyleGood
	StyleBad
	StyleWarn
)

func timestamp() string {
	return time.Now().Format("01-02-2006 15:04:05")
}

func isCapitalisedKey(w string) bool {
	key := strings.TrimSuffix(w, ":")
	if key == "" {
		return false
	}
	return unicode.IsUpper(rune(key[0]))
}

func renderMsg(msg string, msgStyle *color.Color) {
	words := strings.Fields(msg)
	needSpace := false

	for i := 0; i < len(words); {
		w := words[i]

		if w == "->" && i+1 < len(words) && isCapitalisedKey(words[i+1]) {
			if needSpace {
				fmt.Print(" ")
			}
			styleArrow.Print("->")
			fmt.Print(" ")
			styleArrowVal.Printf("%s", words[i+1])
			i += 2
			needSpace = true
			continue
		}

		if strings.HasSuffix(w, ":") && isCapitalisedKey(w) && i+1 < len(words) {
			if needSpace {
				fmt.Print("  ")
			}
			styleKVKey.Printf("%s", w[:len(w)-1])
			styleKVSep.Print(":")
			fmt.Print(" ")
			styleKVVal.Printf("%s", words[i+1])
			i += 2
			needSpace = true
			continue
		}

		if needSpace {
			fmt.Print(" ")
		}
		msgStyle.Printf("%s", w)
		i++
		needSpace = true
	}

	fmt.Println()
}

func printLog(level int, stack, msg string, msgStyle *color.Color) {
	logMutex.Lock()
	defer logMutex.Unlock()

	styleTimestamp.Printf("%s", timestamp())
	fmt.Print("  ")

	switch level {
	case Info:
		styleInfo.Printf("%-5s", "INFO")
	case Error:
		styleError.Printf("%-5s", "ERROR")
	case Fatal:
		styleFatal.Printf("%-5s", "FATAL")
	}

	styleSep.Print(" ┃ ")
	renderMsg(msg, msgStyle)
}

func LogInfo(stack, format string, args ...any) {
	printLog(Info, stack, fmt.Sprintf(format, args...), styleMsg)
}

func LogSuccess(stack, format string, args ...any) {
	printLog(Info, stack, fmt.Sprintf(format, args...), styleMsgGood)
}

func LogError(stack, format string, args ...any) {
	printLog(Error, stack, fmt.Sprintf(format, args...), styleMsgBad)
}

func LogPanic(stack, format string, args ...any) {
	printLog(Fatal, stack, fmt.Sprintf(format, args...), styleMsgBad)
	os.Exit(1)
}

func LogSummary(title string, fields []SummaryField) {
	logMutex.Lock()
	defer logMutex.Unlock()

	const (
		minWidth = 40
		padding  = 4
		keyW     = 22
	)

	maxValueLen := 0
	for _, f := range fields {
		s := fmt.Sprintf("%v", f.Value)
		if len(s) > maxValueLen {
			maxValueLen = len(s)
		}
	}
	if len(title) > maxValueLen {
		maxValueLen = len(title)
	}

	width := keyW + maxValueLen + padding*2 + 2
	if width < minWidth {
		width = minWidth
	}

	rightCol := width - keyW - padding - 2

	cBorder := color.New(color.FgHiBlack)
	cTitle := color.New(color.FgHiMagenta, color.Bold)
	cKey := color.New(color.FgWhite)

	styleColor := func(s FieldStyle) *color.Color {
		switch s {
		case StyleGood:
			return color.New(color.FgHiGreen)
		case StyleBad:
			return color.New(color.FgHiRed)
		case StyleWarn:
			return color.New(color.FgHiYellow)
		default:
			return color.New(color.FgHiCyan)
		}
	}

	line := func(l, r, fill string) string {
		return l + strings.Repeat(fill, width) + r
	}

	center := func(s string, w int) string {
		s = truncate(s, w)
		pad := (w - len(s)) / 2
		right := w - pad - len(s)
		return strings.Repeat(" ", pad) + s + strings.Repeat(" ", right)
	}

	fmt.Println()
	cBorder.Println(line("╭", "╮", "─"))
	cBorder.Print("│")
	cTitle.Print(center(strings.ToUpper(title), width))
	cBorder.Println("│")
	cBorder.Println(line("├", "┤", "─"))

	for _, f := range fields {
		valueStr := truncate(fmt.Sprintf("%v", f.Value), rightCol)
		vc := styleColor(f.Style)

		cBorder.Print("│ ")
		cKey.Printf("%-*s", keyW, truncate(f.Key, keyW))
		fmt.Print(" ")
		vc.Printf("%*s", rightCol, valueStr)
		fmt.Print(" ")
		cBorder.Println("│")
	}

	cBorder.Println(line("╰", "╯", "─"))
	fmt.Println()
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

func LogMessages[T constraints.Integer, S comparable](level T, message S, stackTrace string) {
	msg := fmt.Sprintf("%v", message)
	switch int(level) {
	case Info:
		printLog(Info, stackTrace, msg, styleMsgMuted)
	case Error:
		printLog(Error, stackTrace, msg, styleMsgBad)
	case Fatal:
		printLog(Fatal, stackTrace, msg, styleMsgBad)
	}
}

func MenuOptions() string {
	reader := bufio.NewReader(os.Stdin)

	cBorder := color.New(color.FgHiBlack)
	cTitle := color.New(color.FgHiMagenta, color.Bold)
	cNum := color.New(color.FgHiBlack)
	cOption := color.New(color.FgHiCyan)
	cPrompt := color.New(color.FgMagenta, color.Bold)

	const width = 36
	border := "╭" + strings.Repeat("─", width) + "╮"
	divider := "├" + strings.Repeat("─", width) + "┤"
	bottom := "╰" + strings.Repeat("─", width) + "╯"

	center := func(s string) string {
		pad := (width - len(s)) / 2
		if pad < 0 {
			pad = 0
		}
		return strings.Repeat(" ", pad) + s
	}

	fmt.Println()
	cBorder.Println(border)
	cBorder.Print("│")
	cTitle.Printf("%-*s", width, center("select an option"))
	cBorder.Println("│")
	cBorder.Println(divider)

	options := []struct{ num, label string }{
		{"1", "Checker"},
		{"2", "Generator"},
		{"3", "Streamer"},
	}
	for _, o := range options {
		cBorder.Print("│  ")
		cNum.Printf("  %s) ", o.num)
		cOption.Printf("%-*s", width-8, o.label)
		cBorder.Println("│")
	}

	cBorder.Println(bottom)
	fmt.Println()
	cPrompt.Print("  >>> ")

	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

func AskInput(question string) string {
	reader := bufio.NewReader(os.Stdin)
	cQ := color.New(color.FgHiWhite)
	cPrompt := color.New(color.FgMagenta, color.Bold)
	cQ.Print(question)
	cPrompt.Print(" >>> ")
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}
