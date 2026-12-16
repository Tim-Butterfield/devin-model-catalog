package devin

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The HTML models page is rendered by the documentation site, and it embeds
// the page's MDX source in compiled form: a JSON string under
// "compiledSource" whose text is JavaScript such as
//
//	const modelCostData=[{"tier":`TEAMS_TIER_PRO`,"model_uid":`adaptive`,…}];
//	const ModelCosts=({data,tier})=>{…};
//	…_jsxs(Tabs,{children:[_jsxs(Tab,{title:`Self-serve`,children:[…
//	    _jsx(ModelCosts,{data:modelCostData,tier:`TEAMS_TIER_PRO`})…]}),…]})…
//	return{modelCostData,ModelCosts,ModelsTable,default:MDXContent};
//
// It carries the same structure as the MDX source — the catalog array, the
// components and the dataset tabs — so it is read into the same Page. Only
// literals are read and no JavaScript is executed; a value that is not a
// literal makes the read fail rather than be guessed.

const (
	compiledSourceKey  = `"compiledSource":`
	compiledCostMarker = "const modelCostData="
)

var (
	compiledExports       = regexp.MustCompile(`return\{([^{}]*\bdefault:MDXContent[^{}]*)\}`)
	compiledTabsCall      = regexp.MustCompile(`_jsxs?\(Tabs,\{`)
	compiledTabCall       = regexp.MustCompile(`_jsxs?\(Tab,\{`)
	compiledComponentCall = regexp.MustCompile(`_jsxs?\(([A-Z][A-Za-z0-9_]*),`)
)

// pageSource returns the source to parse and whether it is compiled. A
// document without an embedded compiled source is read as MDX, unless it is
// an HTML page, which then has nothing this version can read.
func pageSource(doc string) (string, bool, error) {
	if !strings.Contains(doc, compiledSourceKey) {
		head := strings.ToLower(doc[:min(len(doc), 512)])
		if strings.Contains(head, "<!doctype html") || strings.Contains(head, "<html") {
			return "", false, fmt.Errorf("the HTML page embeds no compiled page source: the source shape has changed or the response is incomplete")
		}
		return doc, false, nil
	}
	var found []string
	for at := 0; ; {
		i := strings.Index(doc[at:], compiledSourceKey)
		if i == -1 {
			break
		}
		at += i + len(compiledSourceKey)
		var src string
		// A value that is not a complete JSON string (a truncated page) is
		// skipped; if no other source carries the catalog, the read fails below.
		if err := json.NewDecoder(strings.NewReader(doc[at:])).Decode(&src); err != nil {
			continue
		}
		if strings.Contains(src, compiledCostMarker) && !slices.Contains(found, src) {
			found = append(found, src)
		}
	}
	switch len(found) {
	case 0:
		return "", true, fmt.Errorf("modelCostData not found in the page's compiled source: the source shape has changed or the response is incomplete")
	case 1:
		return found[0], true, nil
	}
	return "", true, fmt.Errorf("the page embeds %d different compiled sources that define modelCostData; this version cannot tell which one is the catalog", len(found))
}

// extractCompiledCostData reads the `const modelCostData=[…]` literal.
func extractCompiledCostData(src string) ([]Record, []json.RawMessage, error) {
	start := strings.Index(src, compiledCostMarker)
	if start == -1 {
		return nil, nil, fmt.Errorf("modelCostData not found: the source shape has changed or the response is incomplete")
	}
	open := start + len(compiledCostMarker)
	if open >= len(src) || src[open] != '[' {
		return nil, nil, fmt.Errorf("modelCostData is present but is not an array literal")
	}
	end, err := matchBracket(src, open, '[', ']')
	if err != nil {
		return nil, nil, fmt.Errorf("modelCostData array is unterminated (the response is incomplete): %w", err)
	}
	if after := strings.TrimLeft(src[end+1:], " \t\r\n"); after != "" && strings.IndexByte(".[(?+-*/%&|<>=!,", after[0]) >= 0 {
		return nil, nil, fmt.Errorf("modelCostData is not a plain array literal (followed by %q)", after[:min(len(after), 12)])
	}
	entries, err := parseJSObjectArray(src[open:end+1], "modelCostData")
	if err != nil {
		return nil, nil, err
	}
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("modelCostData is empty; refusing to treat that as a valid catalog")
	}
	records := make([]Record, len(entries))
	raws := make([]json.RawMessage, len(entries))
	for i, e := range entries {
		for _, f := range e.Fields {
			if f.Value.Kind == jsIdentifier {
				return nil, nil, fmt.Errorf("modelCostData[%d].%s is the expression %q, not a literal value", i, f.Key, f.Value.Text)
			}
		}
		raws[i] = json.RawMessage(e.rawJSON())
		if err := json.Unmarshal(raws[i], &records[i]); err != nil {
			return nil, nil, fmt.Errorf("decoding modelCostData[%d]: %w", i, err)
		}
	}
	return records, raws, nil
}

// compiledComponents lists the components the compiled source exports.
func compiledComponents(src string) map[string]bool {
	out := map[string]bool{}
	m := compiledExports.FindStringSubmatch(src)
	if m == nil {
		return out
	}
	for _, name := range strings.Split(m[1], ",") {
		name = strings.TrimSpace(name)
		if name != "" && !strings.Contains(name, ":") && name[0] >= 'A' && name[0] <= 'Z' {
			out[name] = true
		}
	}
	return out
}

// parseCompiledDatasets reads the tab blocks of the compiled page content.
func parseCompiledDatasets(src string, components map[string]bool, facts pageFacts) ([]Dataset, error) {
	var blocks [][]Dataset
	for _, loc := range compiledTabsCall.FindAllStringIndex(src, -1) {
		open := loc[1] - 1
		end, err := matchBracket(src, open, '{', '}')
		if err != nil {
			return nil, fmt.Errorf("a Tabs block is never closed: the response is incomplete")
		}
		tabs := parseCompiledTabs(src[open:end+1], components, facts)
		if slices.ContainsFunc(tabs, rendersComponent) {
			blocks = append(blocks, tabs)
		}
	}
	return chooseDatasetBlock(blocks)
}

// parseCompiledTabs reads each Tab call directly inside a Tabs block. A tab's
// title is its own title property, never one of a nested element; its dataset
// is the first catalog component it renders.
func parseCompiledTabs(block string, components map[string]bool, facts pageFacts) []Dataset {
	var out []Dataset
	for at := 0; at < len(block); {
		loc := compiledTabCall.FindStringIndex(block[at:])
		if loc == nil {
			break
		}
		open := at + loc[1] - 1
		end, err := matchBracket(block, open, '{', '}')
		if err != nil {
			break
		}
		props := block[open : end+1]
		at = end + 1

		d := Dataset{Position: len(out) + 1, Attributes: map[string]string{}}
		for _, p := range topLevelProps(props) {
			if p.key == "title" {
				d.DisplayName = strings.TrimSpace(p.value)
			}
		}
		for _, m := range compiledComponentCall.FindAllStringSubmatchIndex(props, -1) {
			name := props[m[2]:m[3]]
			if !components[name] {
				continue
			}
			d.Component = name
			if m[1] < len(props) && props[m[1]] == '{' {
				if e, err := matchBracket(props, m[1], '{', '}'); err == nil {
					for _, p := range topLevelProps(props[m[1] : e+1]) {
						d.Attributes[p.key] = p.value
					}
				}
			}
			break
		}
		describeDataset(&d, facts)
		out = append(out, d)
	}
	return out
}

type jsProp struct{ key, value string }

// topLevelProps lists the properties of an object literal `{…}` with their
// values: a string literal's text, or any other value's source text. Spread
// and shorthand entries carry no key: value pair and are skipped.
func topLevelProps(obj string) []jsProp {
	inner := obj[1 : len(obj)-1]
	var out []jsProp
	for i := 0; i < len(inner); {
		end := entryEnd(inner, i)
		if key, value, ok := splitProp(strings.TrimSpace(inner[i:end])); ok {
			out = append(out, jsProp{key, value})
		}
		i = end + 1
	}
	return out
}

// entryEnd returns the index of the comma ending the entry that starts at i,
// or len(s) for the last entry.
func entryEnd(s string, i int) int {
	depth := 0
	for ; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\'', '`':
			end, ok := skipString(s, i)
			if !ok {
				return len(s)
			}
			i = end
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}
	return len(s)
}

func splitProp(entry string) (string, string, bool) {
	if entry == "" {
		return "", "", false
	}
	var key, rest string
	switch entry[0] {
	case '"', '\'', '`':
		end, ok := skipString(entry, 0)
		if !ok {
			return "", "", false
		}
		key, rest = entry[1:end], entry[end+1:]
	default:
		n := 0
		for n < len(entry) && (isIdentStart(entry[n]) || (entry[n] >= '0' && entry[n] <= '9')) {
			n++
		}
		if n == 0 {
			return "", "", false
		}
		key, rest = entry[:n], entry[n:]
	}
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, ":") {
		return "", "", false
	}
	value := strings.TrimSpace(rest[1:])
	if value != "" && strings.IndexByte(`"'`+"`", value[0]) >= 0 {
		if end, ok := skipString(value, 0); ok && end == len(value)-1 && !strings.Contains(value, "${") {
			value = value[1:end]
		}
	}
	return key, value, true
}
