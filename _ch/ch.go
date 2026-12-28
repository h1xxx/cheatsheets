package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	fp "path/filepath"
	str "strings"
	"unicode/utf8"
)

type itemT struct {
	section string
	desc    string
	info    string
}

type argsT struct {
	checkOnly     bool
	getAllFiles   bool
	caseSensitive bool
	query         []string
	queryNeg      []string
	rootDir       string
	cheatDirs     []string
	files         []string
	filesFixed    []string
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		printHelp()
		os.Exit(0)
	}
	args := parseArgs()

	var items []itemT
	for _, file := range args.files {
		if args.checkOnly {
			fmt.Printf("checking %s...\n",
				str.TrimPrefix(file, args.rootDir+"/"))
			checkFile(file)
			continue
		}
		items = append(items, parseFile(args, file)...)
	}

	if args.checkOnly {
		fmt.Println("all ok.")
	}

	if len(items) > 0 {
		printItems(items, args)
	}
}

func checkFile(file string) {
	var section string
	var i, emptyCount int
	var isUnderline, parStart bool

	fd, err := os.Open(file)
	errExit(err)
	defer fd.Close()

	input := bufio.NewScanner(fd)
	for input.Scan() {
		i++
		line := input.Text()

		// every file must start with section title
		if i == 1 && line == "" {
			errExit(errors.New("line 1: can't be empty"))
		}
		if i == 2 && !str.HasPrefix(line, "==") {
			errExit(errors.New("line 1-2: must be a section title"))
		}

		// check for correct spacing between paragraphs
		if line != "" {
			if emptyCount == 2 || emptyCount > 3 {
				msg := "line %d: wrong paragraph separation"
				errExit(fmt.Errorf(msg, i))
			}
			parStart = emptyCount == 1
		} else {
			emptyCount++
			continue
		}

		// every paragraph must start with a description
		if parStart && !str.HasPrefix(line, "# ") {
			msg := "line %d: paragraph must have a description"
			errExit(fmt.Errorf(msg, i))
		}

		// section title must be underlined
		if isUnderline && str.Trim(line, "=") != "" {
			msg := "line %d: section title must be followed by "
			msg += "a line with ==="
			errExit(fmt.Errorf(msg, i))
		}
		if isUnderline && len(line) != utf8.RuneCountInString(section) {
			msg := "line %d: section underscore must be the same "
			msg += "length as the section title"
			errExit(fmt.Errorf(msg, i))
		}

		// no trailing spaces or tabs
		if str.HasSuffix(line, " ") || str.HasSuffix(line, "\t") {
			msg := "line %d: trailing tab or space"
			errExit(fmt.Errorf(msg, i))
		}

		// section title is always followed by its underline
		isUnderline = i == 1 || emptyCount == 3
		section = line
		emptyCount = 0
	}
	errExit(input.Err())

	if i < 2 {
		errExit(errors.New("line 1-2: must be a section title"))
	}
}

func parseFile(args argsT, file string) []itemT {
	var section string
	var item itemT
	var items []itemT
	var i, emptyCount int

	fd, err := os.Open(file)
	errExit(err)
	defer fd.Close()

	input := bufio.NewScanner(fd)
	for input.Scan() {
		i++
		line := input.Text()

		if line == "" {
			emptyCount++
			continue
		}

		cheatFile := fp.Base(file)
		var cheatDir string
		if fp.Dir(file) != args.rootDir {
			cheatDir = fp.Base(fp.Dir(file)) + "/"
		}

		lineType := getLineType(i, emptyCount, line, item)
		switch lineType {
		case "section":
			item.section = section
			if itemMatch(item, args) {
				items = append(items, item)
			}
			item = itemT{}
			section = cheatDir + cheatFile + " :: " + line
		case "desc":
			item.desc += line + "\n"
		case "info":
			item.info += line + "\n"
		case "new_item":
			item.section = section
			if itemMatch(item, args) {
				items = append(items, item)
			}
			item = itemT{}
			item.desc = line + "\n"
		case "ignore":
			continue
		}
		emptyCount = 0
	}
	errExit(input.Err())

	item.section = section
	if itemMatch(item, args) {
		items = append(items, item)
	}

	return items
}

// returns line types: "section", "desc", "info", "new_item" or "ignore"
func getLineType(i, emptyCount int, line string, item itemT) string {
	switch {
	case emptyCount == 3 || i == 1:
		return "section"

	// ignore lines with underscores
	case str.Replace(line, "=", "", -1) == "":
		return "ignore"

	case emptyCount == 1:
		return "new_item"

	case str.HasPrefix(line, "# ") && item.info == "":
		return "desc"

	default:
		return "info"
	}
}

func itemMatch(item itemT, args argsT) bool {
	section := item.section
	desc := item.desc
	info := item.info

	if desc == "" && info == "" {
		return false
	}

	if !args.caseSensitive {
		section = str.ToLower(section)
		desc = str.ToLower(desc)
		info = str.ToLower(info)
	}

	for _, q := range args.queryNeg {
		if !args.caseSensitive {
			q = str.ToLower(q)
		}

		sectionHasQ := str.Contains(section, q)
		descHasQ := str.Contains(desc, q)
		infoHasQ := str.Contains(info, q)

		if sectionHasQ || descHasQ || infoHasQ {
			return false
		}
	}

	for _, q := range args.query {
		if !args.caseSensitive {
			q = str.ToLower(q)
		}

		sectionHasQ := str.Contains(section, q)
		descHasQ := str.Contains(desc, q)
		infoHasQ := str.Contains(info, q)

		if !sectionHasQ && !descHasQ && !infoHasQ {
			return false
		}
	}

	return true
}

func printItems(items []itemT, args argsT) {
	var section string
	for _, item := range items {
		if section != item.section {
			section = item.section
			fmt.Printf("\033[1m%s\033[0m\n\n", section)
		}

		// highlight keywords from the query
		desc := highlightKeywords(item.desc, args)
		info := highlightKeywords(item.info, args)

		fmt.Printf("%s", desc)
		fmt.Printf("%s\n", info)
	}
}

func highlightKeywords(in string, args argsT) string {
	red := "\033[1;31m"
	reset := "\033[0m"

	// marking bytes merges overlapping and adjacent keywords
	marked := make([]bool, len(in))
	for _, q := range args.query {
		markKeyword(marked, in, q, args.caseSensitive)
	}

	var out str.Builder
	var isRed bool
	for i := 0; i < len(in); i++ {
		if marked[i] && !isRed {
			out.WriteString(red)
		}
		if !marked[i] && isRed {
			out.WriteString(reset)
		}
		isRed = marked[i]
		out.WriteByte(in[i])
	}
	if isRed {
		out.WriteString(reset)
	}

	return out.String()
}

// marks bytes of all occurrences of the keyword
func markKeyword(marked []bool, in, keyword string, caseSensitive bool) {
	for i := 0; i+len(keyword) <= len(in); i++ {
		end := i + len(keyword)
		part := in[i:end]

		// lowercasing the whole input could change byte offsets
		match := part == keyword
		if !caseSensitive {
			match = str.EqualFold(part, keyword)
		}
		if !match {
			continue
		}

		for j := i; j < end; j++ {
			marked[j] = true
		}
	}
}

func parseArgs() argsT {
	var args argsT

	homeDir, err := os.UserHomeDir()
	errExit(err)
	args.rootDir = fp.Join(homeDir, ".local/share/cheatsheets")

	queryStart := parseOptions(&args, os.Args)

	var dirArgs []string
	for _, arg := range os.Args[queryStart:] {
		switch {
		case arg == ".":
			args.getAllFiles = true

		case str.HasPrefix(arg, "!"):
			args.queryNeg = append(args.queryNeg,
				str.TrimPrefix(arg, "!"))

		case str.HasPrefix(arg, ".."):
			args.filesFixed = append(args.filesFixed,
				str.TrimPrefix(arg, ".."))

		case str.HasPrefix(arg, "."):
			dirArgs = append(dirArgs, arg)

		default:
			args.query = append(args.query, arg)
		}
	}

	if len(dirArgs) == 0 {
		args.cheatDirs = append(args.cheatDirs, args.rootDir)
	} else {
		args.cheatDirs = getCheatDirs(args.rootDir, dirArgs)
	}

	if args.getAllFiles {
		args.files = getAllFiles(args.rootDir)
	} else {
		for _, d := range args.cheatDirs {
			args.files = append(args.files, getFiles(d)...)
		}
	}

	if len(args.filesFixed) != 0 {
		args.files = filterFiles(args.files, args.filesFixed)
	}

	return args
}

// returns index of the first query arg, options after it are keywords
func parseOptions(args *argsT, osArgs []string) int {
	for i := 1; i < len(osArgs); i++ {
		switch osArgs[i] {
		case "-d":
			// without a valid dir -d is a keyword
			if i+1 >= len(osArgs) || !pathIsDir(osArgs[i+1]) {
				return i
			}
			i++
			args.rootDir = fp.Clean(osArgs[i])

		case "-c":
			args.checkOnly = true
			args.getAllFiles = true

		case "-s":
			args.caseSensitive = true

		default:
			return i
		}
	}
	return len(osArgs)
}

func getAllFiles(rootDir string) []string {
	res := getFiles(rootDir)
	dirs := getDirs(rootDir)
	for _, d := range dirs {
		dir := fp.Join(rootDir, d)
		subFiles := getFiles(dir)
		res = append(res, subFiles...)
	}
	return res
}

func filterFiles(files, names []string) []string {
	var res []string
	for _, f := range files {
		if containsAny(fp.Base(f), names) {
			res = append(res, f)
		}
	}
	return res
}

func containsAny(s string, substrs []string) bool {
	for _, sub := range substrs {
		if str.Contains(s, sub) {
			return true
		}
	}
	return false
}

func getDirs(path string) []string {
	var dirs []string
	files, err := os.ReadDir(path)
	errExit(err)
	for _, d := range files {
		dir := fp.Join(path, d.Name())
		if !pathIsDir(dir) || skipFile(d.Name()) {
			continue
		}
		dirs = append(dirs, d.Name())
	}
	return dirs
}

func getCheatDirs(rootDir string, dirArgs []string) []string {
	var cheatDirs, names []string
	dirs := getDirs(rootDir)

	for _, arg := range dirArgs {
		name := str.TrimPrefix(arg, ".")
		if !str.Contains(str.Join(dirs, "\n"), name) {
			errExit(fmt.Errorf("no dir found containing %s", name))
		}
		names = append(names, name)
	}

	for _, d := range dirs {
		if containsAny(d, names) {
			cheatDirs = append(cheatDirs, fp.Join(rootDir, d))
		}
	}

	return cheatDirs
}

func getFiles(dir string) []string {
	var res []string
	files, err := os.ReadDir(dir)
	errExit(err)
	for _, f := range files {
		file := fp.Join(dir, f.Name())
		if !pathIsDir(file) && !skipFile(f.Name()) {
			res = append(res, file)
		}
	}
	return res
}

func skipFile(file string) bool {
	if str.HasPrefix(file, ".") || str.HasPrefix(file, "_") {
		return true
	}
	return false
}

func pathIsDir(path string) bool {
	fileInfo, err := os.Stat(path)
	if err != nil {
		return false
	}
	return fileInfo.IsDir()
}

func errExit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func printHelp() {
	help := `syntax: ch [-s] [-d <dir>] [-c] [.<dir>] [..<file>] [query]

parameters must precede the query, otherwise they are keywords

parameters:
-s	case sensitive search
-d	dir containing cheatsheets (default: ~/.local/share/cheatsheets/)
-c	only check syntax of all cheatsheets
-h	this help

query:
.		search all dirs and files
.dir_str	search only in subdirectories containing string 'dir_str'
..file_str	search only in files containing string 'file_str'
keyword		find a string 'keyword' in cheatsheet items
!keyword	don't print items containing 'keyword'

examples:
ch remove user !wget
ch .go ..time string
ch -s ESS
`
	fmt.Print(help)
}
