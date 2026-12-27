package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"regexp"
	"strings"
)

// The cards (MCP Apps): one for downloads, one for titles and their releases. A
// page is part of this module and holds no data. Only posters come from elsewhere. Its host passes
// the tool results to it and sends its calls back here as ordinary tools/call
// requests, with the same checks. A client without MCP Apps ignores the link to
// a card and has the text of the answer.
var (
	//go:embed card.html
	cardSource string
	//go:embed film.html
	filmSource string
	//go:embed card_shared.css
	sharedStyle string
	//go:embed card_shared.js
	sharedScript string
	//go:embed card_releases.js
	releaseScript string
	//go:embed card_controls.js
	controlScript string
)

var cardSum = regexp.MustCompile(`^[0-9a-f]{12}\.html$`)

const appMIME = "text/html;profile=mcp-app"

// seenHint follows the data of every answer that has a card, for the model. The
// server cannot tell whether the chat draws it, so it is worded for both. Not every
// card has buttons for changes, so none of these texts promises them.
const seenHint = "If your app shows this tool's card, the person already sees all of the data above in it, live, with buttons where something can be done. " +
	"Then do not show it again: no second card, widget, table, list, progress bar or button. Answer in one or two short sentences with only what the card does not say. " +
	"If no card is shown, give the data as text."

// What ChatGPT tells its model about a card that it has drawn (openai/widgetDescription).
const (
	aboutDownloads = "Live card of the download queue, films and series only. It already shows for each download the title, state, progress, size, speed and time left, and refreshes itself. If changes are allowed, it has buttons to pause, resume, replace and remove. " + aboutBoth
	aboutTitles    = "Interactive card with the titles or releases that were found. It already shows them with posters, quality, size and seeds. If changes are allowed, films have buttons to add them, releases to download them, and a download started here to pause, resume or remove it; series titles have none. " + aboutBoth
	aboutBoth      = "Do not repeat or redraw any of it as a card, widget, table, list or button. Add one short sentence at most."
)

type card struct {
	name, page, uri, about string
	images                 []string // the hosts it may load images from
}

// Every request runs in a fresh instance, so the pages are put together only
// when they are asked for.
func downloadsCard() card { return assemble("streamline-downloads", cardSource, aboutDownloads) }
func titlesCard() card {
	c := assemble("streamline-titles", filmSource, aboutTitles)
	c.images = []string{"https://image.tmdb.org"}
	return c
}

var cardTools = []string{"download_queue", "download_status", "search_movie_titles", "search_series_titles", "search_movie_releases", "search_series_releases"}

// cardLinks gives the address of its card for each tool that has one.
func cardLinks() map[string]string {
	downloads, titles, links := downloadsCard().uri, titlesCard().uri, map[string]string{}
	for _, name := range cardTools {
		if links[name] = titles; strings.HasPrefix(name, "download_") {
			links[name] = downloads
		}
	}
	return links
}

// tight takes out of a line of a script the spaces, and the semicolons at the end of a
// block, that nothing needs, and writes true, false and const in shorter forms: no page uses
// them as names, and none assigns to a const. It leaves strings and regular expressions alone, and all
// that follows a quote or a slash whose end it does not find, or a template.
func tight(line string) string {
	const free = ",;:{}()[]=<>&|?!*+-"
	var out strings.Builder
	var last byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if (c == 't' || c == 'f' || c == 'c') && !inName(last) {
			if m := longWord.FindString(line[i:]); m != "" {
				out.WriteString(map[string]string{"true": "!0", "false": "!1", "const": "let"}[m])
				i, last = i+len(m)-1, '0'
				continue
			}
		}
		switch {
		case c == '/' && last == ' ' && strings.HasPrefix(line[i:], "/ "): // a division
			short := strings.TrimSuffix(out.String(), " ")
			out.Reset()
			out.WriteString(short)
			out.WriteByte(c)
			i++
			last = c
			continue
		case c == '"', c == '\'', c == '/' && (last == 0 || strings.IndexByte("(,=:[!&|?{;", last) >= 0 || strings.HasSuffix(out.String(), "return ")):
			n := literal(line[i:], c)
			if n == 0 {
				return out.String() + line[i:]
			}
			out.WriteString(line[i : i+n])
			i, last = i+n-1, c
			continue
		case c == '`', c == '/':
			return out.String() + line[i:]
		case c == ' ' && i+1 < len(line) && (last == '+' || last == '-') && last == line[i+1]: // a + +b
		case c == ' ' && (strings.IndexByte(free, last) >= 0 || i+1 < len(line) && strings.IndexByte(free, line[i+1]) >= 0):
			continue
		case c == ';' && strings.HasPrefix(strings.TrimLeft(line[i+1:], " "), "}"):
			continue
		}
		out.WriteByte(c)
		last = c
	}
	return out.String()
}

var longWord = regexp.MustCompile(`^(?:true|false|const)\b`)

// textPair is a line of the tables of texts, one text in both languages. It becomes one string,
// which said in card_shared.js takes apart.
var textPair = regexp.MustCompile(`^(\w+: )\["((?:[^"\\|]|\\.)*)", "((?:[^"\\|]|\\.)*)"\]([},;]*\n)$`)

func inName(c byte) bool {
	return c == '_' || c == '$' || c == '.' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// literal is the length of the string or the regular expression that s begins with, 0
// when it does not end. In a class of a regular expression a slash ends nothing.
func literal(s string, end byte) int {
	class := false
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case end == '/' && c == '[':
			class = true
		case c == ']':
			class = false
		case c == end && !class:
			return i + 1
		}
	}
	return 0
}

// Values of attributes that need no quotes.
var plainValue = regexp.MustCompile(`="([\w-]+)"`)

// assemble puts the shared parts into a page, without the indents, the lines that
// hold only a comment, needless spaces and most line breaks.
// Clients may keep a page by its address, so a changed page, or a changed description
// of it, gets a new one.
func assemble(name, source, about string) card {
	var short []byte
	style, script := false, false
	open, ended := map[int]bool{}, -1 // the indents of declarations that go on, and that of one that has just ended
	for line := range strings.Lines(strings.NewReplacer("/*shared.css*/\n", sharedStyle, "/*shared.js*/\n", sharedScript, "/*releases.js*/\n", releaseScript, "/*controls.js*/\n", controlScript).Replace(source)) {
		indent := len(line)
		line = strings.TrimLeft(line, " ")
		if indent -= len(line); strings.HasPrefix(line, "//") {
			continue
		}
		if script {
			line = tight(textPair.ReplaceAllString(line, `$1"$2|$3"$4`))
			if n := len(short); line[0] == '}' && short[n-1] == ';' {
				short = short[:n-1]
			}
			// Declarations that follow each other become one statement. The indent tells where
			// one that takes several lines ends.
			single := strings.Index(line, ";") == len(line)-2
			switch starts := strings.HasPrefix(line, "let "); {
			case starts && ended == indent:
				short[len(short)-1] = ','
				line = line[len("let "):]
				fallthrough
			case starts:
				ended, open[indent] = -1, true
				if single {
					ended, open[indent] = indent, false
				}
			case open[indent]:
				ended, open[indent] = -1, false
				if single && line[0] == '}' {
					ended = indent
				}
			default:
				ended = -1
			}
		} else if !style {
			line = plainValue.ReplaceAllString(line, "=$1")
		}
		style = (style || strings.HasPrefix(line, "<style>")) && !strings.HasPrefix(line, "</style>")
		// Every statement ends with a semicolon, so nothing relies on these breaks.
		if n := len(line) - 2; n >= 0 && (style && line[n] == '}' || script && strings.IndexByte(";,{}([:?&|=", line[n]) >= 0) {
			line = line[:n+1]
		}
		script = script || strings.HasPrefix(line, "<script>")
		short = append(short, line...)
	}
	page := string(short)
	sum := sha256.Sum256([]byte(page + about))
	return card{name: name, page: page, about: about, images: []string{}, uri: "ui://streamline/" + name + "-" + hex.EncodeToString(sum[:6]) + ".html"}
}

func cardList() []any {
	var list []any
	for _, c := range []card{downloadsCard(), titlesCard()} {
		list = append(list, map[string]any{"uri": c.uri, "name": c.name, "mimeType": appMIME})
	}
	return list
}

// readCard also gives the present page at any earlier address of the same card. A chat
// keeps the list of tools, and with it the old address, until somebody refreshes it.
func readCard(uri string) map[string]any {
	for _, c := range []card{downloadsCard(), titlesCard()} {
		if sum, ok := strings.CutPrefix(uri, "ui://streamline/"+c.name+"-"); ok && cardSum.MatchString(sum) {
			return map[string]any{"uri": uri, "mimeType": appMIME, "text": c.page, "_meta": map[string]any{"ui": map[string]any{
				"prefersBorder": true, "csp": map[string]any{"connectDomains": []string{}, "resourceDomains": c.images},
			}, "openai/widgetDescription": c.about}}
		}
	}
	return nil
}
