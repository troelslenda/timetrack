package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const timeLayout = time.RFC3339

var defaultProjects = []string{
	"medarbejder udvikling",
	"support",
	"drift",
	"tekniske problemer",
	"kursus",
	"etc",
}

type Entry struct {
	ID      string `json:"id"`
	Project string `json:"project,omitempty"`
	Note    string `json:"note"`
	Start   string `json:"start"`
	End     string `json:"end,omitempty"`
}

type Store struct {
	Entries []Entry `json:"entries"`
}

func main() {
	summaryCmd := flag.Bool("summary", false, "Show day-length summary (first start -> last end)")
	project := flag.String("project", "", "Optional project label (future-friendly for Promark project selection)")
	pathFlag := flag.String("file", defaultStorePath(), "Path to timers json file")
	flag.Parse()

	store, err := loadStore(*pathFlag)
	if err != nil {
		exitf("load store: %v", err)
	}

	if *summaryCmd {
		printSummary(store)
		return
	}

	active := findActive(store)
	if active == nil {
		if err := startTimer(store, *project); err != nil {
			exitf("start timer: %v", err)
		}
	} else {
		if err := stopTimer(store, active); err != nil {
			exitf("stop timer: %v", err)
		}
	}

	if err := saveStore(*pathFlag, store); err != nil {
		exitf("save store: %v", err)
	}
}

func startTimer(store *Store, project string) error {
	recent := recentEntries(store, 48*time.Hour)
	defaultNote := ""

	if len(recent) > 0 {
		fmt.Println("Recent timers (last 48h):")
		for _, e := range recent {
			fmt.Printf("  %s | %s | %s\n", formatShort(e.Start), durString(e), renderLine(e))
		}
		fmt.Println()
		selected, err := selectWithFZF(recent)
		if err == nil {
			defaultNote = selected.Note
			if project == "" {
				project = selected.Project
			}
			fmt.Printf("Resuming from selection. Default note: %q\n", defaultNote)
		} else if !errors.Is(err, errNoFZF) {
			fmt.Printf("fzf unavailable or cancelled (%v); continuing with manual entry.\n", err)
		}
	}

	note, err := promptOptional("Start note (optional)", defaultNote)
	if err != nil {
		return err
	}

	project = promptProject(project)

	now := time.Now().UTC()
	entry := Entry{
		ID:      now.Format("20060102T150405.000000000"),
		Project: strings.TrimSpace(project),
		Note:    strings.TrimSpace(note),
		Start:   now.Format(timeLayout),
	}
	store.Entries = append(store.Entries, entry)

	fmt.Printf("Started timer %s at %s\n", entry.ID, entry.Start)
	return nil
}

func stopTimer(store *Store, active *Entry) error {
	defaultNote := strings.TrimSpace(active.Note)
	note, err := promptRequired("Stop note (required)", defaultNote)
	if err != nil {
		return err
	}
	active.Project = promptProject(strings.TrimSpace(active.Project))
	now := time.Now().UTC()
	active.End = now.Format(timeLayout)
	active.Note = strings.TrimSpace(note)

	fmt.Printf("Stopped timer %s at %s (duration %s)\n", active.ID, active.End, durString(*active))
	return nil
}

func recentEntries(store *Store, horizon time.Duration) []Entry {
	cutoff := time.Now().Add(-horizon)
	out := make([]Entry, 0)
	for _, e := range store.Entries {
		t, err := time.Parse(timeLayout, e.Start)
		if err != nil {
			continue
		}
		if t.After(cutoff) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start > out[j].Start })
	return out
}

var errNoFZF = errors.New("fzf not available")

func selectWithFZF(entries []Entry) (Entry, error) {
	if _, err := exec.LookPath("fzf"); err != nil {
		return Entry{}, errNoFZF
	}
	lines := make([]string, 0, len(entries))
	lookup := map[string]Entry{}
	for _, e := range entries {
		line := fmt.Sprintf("%s\t%s\t%s\t%s", e.ID, formatShort(e.Start), durString(e), renderLine(e))
		lines = append(lines, line)
		lookup[line] = e
	}

	cmd := exec.Command("fzf", "--prompt", "resume> ", "--height", "40%", "--reverse")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	out, err := cmd.Output()
	if err != nil {
		return Entry{}, err
	}
	picked := strings.TrimSpace(string(out))
	entry, ok := lookup[picked]
	if !ok {
		return Entry{}, fmt.Errorf("selection not found")
	}
	return entry, nil
}

func renderLine(e Entry) string {
	parts := []string{}
	if e.Project != "" {
		parts = append(parts, "["+e.Project+"]")
	}
	if e.Note != "" {
		parts = append(parts, e.Note)
	} else {
		parts = append(parts, "(no note)")
	}
	return strings.Join(parts, " ")
}

func printSummary(store *Store) {
	groups := map[string][]Entry{}
	for _, e := range store.Entries {
		t, err := time.Parse(timeLayout, e.Start)
		if err != nil {
			continue
		}
		day := t.Local().Format("2006-01-02")
		groups[day] = append(groups[day], e)
	}
	if len(groups) == 0 {
		fmt.Println("No entries yet.")
		return
	}
	days := make([]string, 0, len(groups))
	for day := range groups {
		days = append(days, day)
	}
	sort.Strings(days)

	fmt.Println("Day span summary (last end - first start):")
	for _, day := range days {
		entries := groups[day]
		sort.Slice(entries, func(i, j int) bool { return entries[i].Start < entries[j].Start })
		firstStart, err := time.Parse(timeLayout, entries[0].Start)
		if err != nil {
			continue
		}
		lastEnd := firstStart
		for _, e := range entries {
			if e.End == "" {
				continue
			}
			end, err := time.Parse(timeLayout, e.End)
			if err == nil && end.After(lastEnd) {
				lastEnd = end
			}
		}
		fmt.Printf("%s => %s (first %s, last %s)\n", day, humanDuration(lastEnd.Sub(firstStart)), firstStart.Local().Format("15:04"), lastEnd.Local().Format("15:04"))
	}
}

func durString(e Entry) string {
	start, err := time.Parse(timeLayout, e.Start)
	if err != nil {
		return "?"
	}
	end := time.Now().UTC()
	if e.End != "" {
		if parsedEnd, err := time.Parse(timeLayout, e.End); err == nil {
			end = parsedEnd
		}
	}
	return humanDuration(end.Sub(start))
}

func humanDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%02dh%02dm", h, m)
}

func promptProject(current string) string {
	projects := append([]string{}, defaultProjects...)
	if current != "" && !contains(projects, current) {
		projects = append([]string{current}, projects...)
	}

	if picked, err := selectStringWithFZF("project> ", projects); err == nil {
		return picked
	}

	fmt.Println("Select project:")
	for i, p := range projects {
		fmt.Printf("  %d) %s\n", i+1, p)
	}
	choice, err := promptOptional("Project number/name", current)
	if err != nil {
		return current
	}
	choice = strings.TrimSpace(choice)
	if choice == "" {
		return current
	}
	if idx, convErr := parsePositiveInt(choice); convErr == nil && idx >= 1 && idx <= len(projects) {
		return projects[idx-1]
	}
	return choice
}

func selectStringWithFZF(prompt string, values []string) (string, error) {
	if _, err := exec.LookPath("fzf"); err != nil {
		return "", errNoFZF
	}
	cmd := exec.Command("fzf", "--prompt", prompt, "--height", "40%", "--reverse")
	cmd.Stdin = strings.NewReader(strings.Join(values, "\n"))
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func contains(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

func parsePositiveInt(s string) (int, error) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not an integer")
		}
		n = (n * 10) + int(r-'0')
	}
	return n, nil
}

func formatShort(s string) string {
	t, err := time.Parse(timeLayout, s)
	if err != nil {
		return s
	}
	return t.Local().Format("01-02 15:04")
}

func promptOptional(label, def string) (string, error) {
	reader := bufio.NewReader(os.Stdin)
	if def == "" {
		fmt.Printf("%s: ", label)
	} else {
		fmt.Printf("%s [%s]: ", label, def)
	}
	in, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	in = strings.TrimSpace(in)
	if in == "" {
		return def, nil
	}
	return in, nil
}

func promptRequired(label, def string) (string, error) {
	for {
		value, err := promptOptional(label, def)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(value) != "" {
			return value, nil
		}
		fmt.Println("A note is required when stopping a timer.")
	}
}

func findActive(store *Store) *Entry {
	for i := len(store.Entries) - 1; i >= 0; i-- {
		if strings.TrimSpace(store.Entries[i].End) == "" {
			return &store.Entries[i]
		}
	}
	return nil
}

func defaultStorePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "timers.json"
	}
	return filepath.Join(home, ".timetrack", "timers.json")
}

func loadStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	store := &Store{Entries: []Entry{}}
	bytes, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, err
	}
	if len(bytes) == 0 {
		return store, nil
	}
	if err := json.Unmarshal(bytes, store); err != nil {
		return nil, err
	}
	if store.Entries == nil {
		store.Entries = []Entry{}
	}
	return store, nil
}

func saveStore(path string, store *Store) error {
	bytes, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(bytes, '\n'), 0o644)
}

func exitf(msg string, args ...any) {
	fmt.Fprintf(os.Stderr, msg+"\n", args...)
	os.Exit(1)
}
