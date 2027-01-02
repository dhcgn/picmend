// Command glossary collects the terms that a project defines in its comments and
// writes them to one Markdown file. It reads every text file, whatever the
// language. All settings are in glossary.json, so this file is the same in every
// project and can be replaced by a newer copy.
//
//	glossary         writes the Markdown file
//	glossary check   fails if it is out of date or a reference is broken
//
// A comment can define a term, continue a long definition on the next line, and
// point to a term:
//
//	<prefix>:<topic>.<name>=<definition>
//	<prefix>:+=<more of the definition>
//	ref:<prefix>:<topic>.<name>
package main

//go:generate go run .

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const configFile = "glossary.json"

// fallbackPrefix is only for a glossary.json that names no prefix.
const fallbackPrefix = "glossary"

type config struct {
	Prefix  string   `json:"prefix"`  // starts every key, without the colon
	Output  string   `json:"output"`  // the generated file, docs/GLOSSARY.md if empty
	Refresh string   `json:"refresh"` // how this project runs the tool, for messages
	Skip    []string `json:"skip"`    // files and folders that are not read
	Topics  []topic  `json:"topics"`  // the chapters, in this order
}

type topic struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// mention is a place where a term is defined or referred to.
type mention struct {
	key, text string
	file      string
	line      int
}

type glossary struct {
	config
	root     string // the folder of glossary.json
	refs     []mention
	terms    []mention
	problems []string
	anyRef   *regexp.Regexp
	validRef *regexp.Regexp
}

const segment = `[a-z0-9]+(?:-[a-z0-9]+)*`

var (
	validSegment = regexp.MustCompile(`^` + segment + `$`)
	validKey     = regexp.MustCompile(`^` + segment + `(?:\.` + segment + `)+$`)
	assignment   = regexp.MustCompile(`^([^\s=]*)\s*=\s*(.*)$`)

	// What may come before a definition: nothing but comment signs, in any
	// language, or code and then a common comment sign. Quotes are only allowed
	// where they start a comment, so text in string literals doesn't count.
	ownLine  = regexp.MustCompile(`^\s*(?:#?["']\s+|"""\s*|'''\s*|@?(?i:rem|dnl)\s+|[^\pL\pN_"'` + "`" + `$=\\]*)$`)
	trailing = regexp.MustCompile(`[\s;,{}()\[\]](?://+!?|#+|--+|;+|%+|/\*+!?|<!--+|\(\*+|\{-)\s*$`)
	closing  = regexp.MustCompile(`\s*(?:--%?>|--\}\}|\*/\}?|\*\)|-\}|#\}|%>|\*@|"""|''')\s*$`)

	markdownComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	notNewline      = regexp.MustCompile(`[^\n]`)
)

func main() {
	message, err := run(".", os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "glossary:", err)
		os.Exit(1)
	}
	fmt.Println("glossary:", message)
}

func run(dir string, args []string) (string, error) {
	check := len(args) == 1 && args[0] == "check"
	if len(args) > 0 && !check {
		return "", errors.New("the only argument is check")
	}
	g, err := load(dir)
	if err != nil {
		return "", err
	}
	want, err := g.build()
	if err != nil {
		return "", err
	}
	out := filepath.Join(g.root, filepath.FromSlash(g.Output))
	got, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	summary := fmt.Sprintf("%d terms, %s is up to date", len(g.terms), g.Output)
	// Git may have checked the file out with Windows line endings.
	if strings.ReplaceAll(string(got), "\r\n", "\n") == want {
		return summary, nil
	}
	if check {
		return "", fmt.Errorf("%s is out of date. Commit the result of: %s", g.Output, g.Refresh)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	return summary, os.WriteFile(out, []byte(want), 0o644)
}

// load reads the glossary.json in dir or the closest folder above it.
func load(dir string) (*glossary, error) {
	start, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var data []byte
	root := start
	for {
		data, err = os.ReadFile(filepath.Join(root, configFile))
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
		if filepath.Dir(root) == root {
			return nil, fmt.Errorf("no %s in %s or a folder above it", configFile, start)
		}
		root = filepath.Dir(root)
	}

	g := &glossary{root: root}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&g.config); err != nil {
		return nil, fmt.Errorf("%s: %w", configFile, err)
	}
	if g.Prefix = strings.TrimSuffix(g.Prefix, ":"); g.Prefix == "" {
		g.Prefix = fallbackPrefix
		fmt.Fprintf(os.Stderr, "glossary: %s names no prefix, using %s:\n", configFile, g.Prefix)
	}
	if !validSegment.MatchString(g.Prefix) {
		return nil, fmt.Errorf("%s: the prefix %q may only contain a-z, 0-9 and single hyphens", configFile, g.Prefix)
	}
	if g.Output == "" {
		g.Output = "docs/GLOSSARY.md"
	}
	g.Output = path.Clean(filepath.ToSlash(g.Output))
	if g.Refresh == "" {
		g.Refresh = "the glossary tool without check"
	}
	if len(g.Topics) == 0 {
		return nil, fmt.Errorf("%s: there are no topics", configFile)
	}
	seen := map[string]bool{}
	for _, t := range g.Topics {
		if !validSegment.MatchString(t.Key) || seen[t.Key] || t.Title == "" {
			return nil, fmt.Errorf("%s: topic %q needs a title and its own key of a-z, 0-9 and single hyphens, without the prefix", configFile, t.Key)
		}
		seen[t.Key] = true
	}
	p := regexp.QuoteMeta(g.Prefix)
	g.anyRef = regexp.MustCompile(`(?:^|[^\pL\pN_])ref:` + p + `:([\pL\pN_.~/-]*)`)
	g.validRef = regexp.MustCompile(`ref:` + p + `:(` + segment + `(?:\.` + segment + `)+)`)
	return g, nil
}

// build reads all files and returns the text of the generated file.
func (g *glossary) build() (string, error) {
	files, err := g.files()
	if err != nil {
		return "", err
	}
	for _, file := range files {
		content, err := readText(filepath.Join(g.root, filepath.FromSlash(file)))
		if err != nil {
			return "", err
		}
		g.scan(file, content)
	}

	topics, defined := map[string]bool{}, map[string]mention{}
	for _, t := range g.Topics {
		topics[t.Key] = true
	}
	for _, t := range g.terms {
		if first, twice := defined[t.key]; twice {
			g.problem(t.file, t.line, "%s:%s is already defined at %s:%d", g.Prefix, t.key, first.file, first.line)
			continue
		}
		defined[t.key] = t
		if name := strings.SplitN(t.key, ".", 2)[0]; !topics[name] {
			g.problem(t.file, t.line, "%s:%s: %s has no topic %q", g.Prefix, t.key, configFile, name)
		}
		if t.text == "" {
			g.problem(t.file, t.line, "%s:%s has no definition after the =", g.Prefix, t.key)
		}
	}
	for _, r := range g.refs {
		if _, ok := defined[r.key]; !ok {
			g.problem(r.file, r.line, "ref:%s:%s points to a term that is not defined", g.Prefix, r.key)
		}
	}
	if len(g.problems) > 0 {
		return "", fmt.Errorf("%d problems\n  %s", len(g.problems), strings.Join(g.problems, "\n  "))
	}
	if len(g.terms) == 0 {
		return "", fmt.Errorf("no definitions found. Write one in a comment: %s:%s.some-name=What it means.", g.Prefix, g.Topics[0].Key)
	}
	return g.render(), nil
}

func (g *glossary) problem(file string, line int, format string, args ...interface{}) {
	g.problems = append(g.problems, fmt.Sprintf("%s:%d: ", file, line)+fmt.Sprintf(format, args...))
}

// files lists what Git knows or would add, so ignored files never matter.
// Without Git, it lists all files outside hidden and dependency folders.
func (g *glossary) files() ([]string, error) {
	var all []string
	out, err := exec.Command("git", "-C", g.root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err == nil && len(out) > 0 {
		all = strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	} else {
		err := filepath.Walk(g.root, func(name string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			base := info.Name()
			if info.IsDir() && name != g.root && (strings.HasPrefix(base, ".") || base == "node_modules" || base == "vendor") {
				return filepath.SkipDir
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(g.root, name)
			all = append(all, filepath.ToSlash(rel))
			return err
		})
		if err != nil {
			return nil, err
		}
	}

	// Agent skills contain example keys that this project never defines.
	skip := append([]string{g.Output}, g.Skip...)
	for _, file := range all {
		if path.Base(file) == "SKILL.md" && path.Dir(file) != "." {
			skip = append(skip, path.Dir(file))
		}
	}
	var files []string
	seen := map[string]bool{} // Git lists a file several times during a merge
next:
	for _, file := range all {
		if seen[file] {
			continue
		}
		seen[file] = true
		for _, s := range skip {
			if strings.HasPrefix(file+"/", strings.TrimSuffix(filepath.ToSlash(s), "/")+"/") {
				continue next
			}
		}
		files = append(files, file)
	}
	sort.Strings(files)
	return files, nil
}

// readText returns "" for everything that isn't a text file.
func readText(name string) (string, error) {
	info, err := os.Lstat(name)
	if os.IsNotExist(err) { // deleted, but Git still lists it
		return "", nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", err
	}
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 8000)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	if bytes.IndexByte(head[:n], 0) >= 0 {
		return "", nil
	}
	rest, err := io.ReadAll(f)
	return strings.TrimPrefix(string(head[:n])+string(rest), "\ufeff"), err
}

// scan collects the definitions and references of one file.
func (g *glossary) scan(file, content string) {
	lines := strings.Split(content, "\n")
	comments := lines
	switch strings.ToLower(path.Ext(file)) {
	case ".md", ".markdown", ".mdx":
		comments = strings.Split(onlyComments(content), "\n")
	}
	current := -1 // the term that the next line may continue
	for i, line := range lines {
		for _, m := range g.anyRef.FindAllStringSubmatch(line, -1) {
			g.refs = append(g.refs, mention{key: strings.TrimRight(m[1], ".-"), file: file, line: i + 1})
		}
		text, ok := g.afterPrefix(strings.TrimRight(comments[i], "\r"))
		if !ok {
			current = -1
			continue
		}
		text = strings.TrimSpace(closing.ReplaceAllString(text, ""))
		if strings.HasPrefix(text, "+=") {
			if current < 0 {
				g.problem(file, i+1, "%s:+= has to be on the line after a definition", g.Prefix)
				continue
			}
			t := &g.terms[current]
			t.text = strings.TrimSpace(t.text + " " + strings.TrimSpace(text[2:]))
			continue
		}
		current = -1
		m := assignment.FindStringSubmatch(text)
		if m == nil {
			continue // a sentence that happens to start with a key
		}
		if !validKey.MatchString(m[1]) {
			g.problem(file, i+1, "%s:%s is not a valid key. Use %s:<topic>.<name> with a-z, 0-9 and single hyphens", g.Prefix, m[1], g.Prefix)
			continue
		}
		g.terms = append(g.terms, mention{key: m[1], text: m[2], file: file, line: i + 1})
		current = len(g.terms) - 1
	}
}

// afterPrefix returns what follows the prefix if the line has one at the start
// of a comment.
func (g *glossary) afterPrefix(line string) (string, bool) {
	prefix := g.Prefix + ":"
	for from := 0; ; {
		i := strings.Index(line[from:], prefix)
		if i < 0 {
			return "", false
		}
		before := line[:from+i]
		from += i + len(prefix)
		if ownLine.MatchString(before) || trailing.MatchString(before) {
			return line[from:], true
		}
	}
}

// onlyComments blanks the visible text of a Markdown file, which may mention
// keys without defining them.
func onlyComments(content string) string {
	blank := func(s string) string { return notNewline.ReplaceAllString(s, " ") }
	var b strings.Builder
	end := 0
	for _, m := range markdownComment.FindAllStringIndex(content, -1) {
		b.WriteString(blank(content[end:m[0]]))
		b.WriteString("    " + content[m[0]+4:m[1]-3] + "   ")
		end = m[1]
	}
	b.WriteString(blank(content[end:]))
	return b.String()
}

func (g *glossary) render() string {
	sort.Slice(g.terms, func(i, j int) bool { return g.terms[i].key < g.terms[j].key })
	var b strings.Builder
	fmt.Fprintf(&b, "<!-- Generated, do not edit. Change the comments in the source files, then run: %s -->\n", g.Refresh)
	fmt.Fprintf(&b, "# Glossary\n\nThe terms of this project. Each one is defined in a comment in the file on the right, and its key starts with `%s:`.\n", g.Prefix)
	for _, t := range g.Topics {
		fmt.Fprintf(&b, "\n## %s\n", t.Title)
		if t.Text != "" {
			fmt.Fprintf(&b, "\n%s\n", t.Text)
		}
		first := true
		for _, term := range g.terms {
			if !strings.HasPrefix(term.key, t.Key+".") {
				continue
			}
			if first {
				b.WriteString("\n| Key | Meaning | Defined in |\n|---|---|---|\n")
				first = false
			}
			fmt.Fprintf(&b, "| <a id=\"%s\"></a>`%s:%s` | %s | %s |\n", term.key, g.Prefix, term.key, g.cell(term.text), g.link(term.file))
		}
	}
	return b.String()
}

// cell makes a definition safe for a table and its references clickable. Code
// in backticks stays as it is.
func (g *glossary) cell(text string) string {
	parts := strings.Split(text, "`")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = strings.ReplaceAll(parts[i], "<", "&lt;")
		parts[i] = g.validRef.ReplaceAllString(parts[i], "[`"+g.Prefix+":$1`](#$1)")
	}
	return strings.ReplaceAll(strings.Join(parts, "`"), "|", `\|`)
}

// link leaves the line number out, so that the generated file only changes when
// a term does.
func (g *glossary) link(file string) string {
	target, err := filepath.Rel(filepath.Dir(filepath.FromSlash(g.Output)), filepath.FromSlash(file))
	if err != nil {
		return file
	}
	return fmt.Sprintf("[%s](<%s>)", strings.ReplaceAll(file, "|", `\|`), filepath.ToSlash(target))
}
