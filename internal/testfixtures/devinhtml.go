package testfixtures

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// DevinEnterprise is the tier code the current page uses for the
// Enterprise (ACUs) dataset; Enterprise is the code it used before.
const DevinEnterprise = "TEAMS_TIER_DEVIN_ENTERPRISE"

// DevinHTMLPage renders the default page in the shape the site serves today:
// an HTML page embedding the compiled page source, with the enterprise rows
// and tab under the current tier code.
func DevinHTMLPage() string {
	records := DefaultRecords()
	for i := range records {
		if records[i].Tier == Enterprise {
			records[i].Tier = DevinEnterprise
		}
	}
	enterprise := EnterpriseTab
	enterprise.Component = strings.Replace(enterprise.Component, Enterprise, DevinEnterprise, 1)
	return RenderDevinHTMLPage(records, []Tab{SelfServeTab, enterprise, LegacyTab})
}

// RenderDevinHTMLPage renders an HTML page in the published shape: the page
// source compiled to JavaScript, embedded as a JSON string beside a smaller
// compiled source that carries no catalog, as the site's pages do.
func RenderDevinHTMLPage(records []Record, tabs []Tab) string {
	return RenderDevinHTMLPageWithLegacy(records, tabs, DefaultLegacyModels)
}

// RenderDevinHTMLPageWithLegacy renders the HTML page with a specific
// allModels literal.
func RenderDevinHTMLPageWithLegacy(records []Record, tabs []Tab, legacyModels string) string {
	return WrapCompiledSource(CompiledDevinSource(records, tabs, legacyModels))
}

// WrapCompiledSource embeds a compiled page source in an HTML page.
func WrapCompiledSource(src string) string {
	decoy, _ := json.Marshal(`"use strict";const {jsx: _jsx} = arguments[0];return {default: () => _jsx("p", {})};`)
	data, err := json.Marshal(src)
	if err != nil {
		panic(err)
	}
	return `<!DOCTYPE html><html lang="en"><head><title>AI Models</title></head><body><div id="content"></div>` +
		`<script id="snippet" type="application/json">{"snippet":{"compiledSource":` + string(decoy) + `}}</script>` +
		`<script id="page" type="application/json">{"page":{"mdx":{"mdxSource":{"compiledSource":` + string(data) +
		`,"frontmatter":{},"scope":{}}}}}</script></body></html>`
}

// CompiledDevinSource renders the page source as the site compiles it.
func CompiledDevinSource(records []Record, tabs []Tab, legacyModels string) string {
	var sb strings.Builder
	sb.WriteString(`"use strict";const{Fragment:_Fragment,jsx:_jsx,jsxs:_jsxs}=arguments[0];const{useMDXComponents:_provideComponents}=arguments[0];`)
	sb.WriteString("const modelCostData=")
	sb.WriteString(compiledRecords(records))
	sb.WriteString(";const ModelCosts=({data,tier})=>{const _components={a:`a`,..._provideComponents()};" +
		"const longContextFamilies={\"GPT-5.6 Sol\":{threshold:`272K`,input:`$8.00`,cacheInput:`$0.80`,output:`$30.00`,cacheWrite:`$10.00`}," +
		"\"Gemini 3.1 Pro\":{threshold:`200K`,input:`$4.00`,output:`$18.00`}};" +
		"const longContextModelFamilies={\"gpt-5-6-sol-medium\":`GPT-5.6 Sol`,\"gpt-5-6-sol-max\":`GPT-5.6 Sol`,MODEL_GOOGLE_GEMINI_3_1_PRO:`Gemini 3.1 Pro`};" +
		"const isUserFacing=model=>{if(model.model_provider===`MODEL_PROVIDER_UNSPECIFIED`)return false;if(model.label.includes(`[dev]`))return false;" +
		"if(model.label.toLowerCase().includes(`backend only`))return false;return true};" +
		"const isAdaptiveEnterprise=model=>model.model_uid===`adaptive`&&[`TEAMS_TIER_DEVIN_ENTERPRISE`,`TEAMS_TIER_ENTERPRISE_SAAS`].includes(tier);" +
		"const formatPrice=v=>`$${v.toFixed(2)}`;const tierFiltered=tier?data.filter(m=>m.tier===tier):data;" +
		"return _jsx(`div`,{className:`cost-table`,children:tierFiltered.filter(isUserFacing).map(m=>formatPrice(m.input_cost_per_million_usd))})};")
	sb.WriteString("const ModelsTable=({unit=`credits`})=>{const CREDITS_PER_ACU=12.5;const windsurfIcon={light:`https://example.invalid/windsurf.png`};const allModels=")
	sb.WriteString(legacyModels)
	sb.WriteString(";return _jsx(`table`,{children:allModels.length})};")
	sb.WriteString("function _createMdxContent(props){const _components={p:`p`,..._provideComponents(),...props.components},{Note,Tab,Tabs}=_components;" +
		"return _jsxs(_Fragment,{children:[_jsx(_components.p,{children:`Available AI models (synthetic test fixture). Devin's prices start at $0.10.`}),`\n`,_jsxs(Tabs,{children:[")
	for i, t := range tabs {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, "_jsxs(Tab,{title:`%s`,id:`tab-%d`,children:[_jsx(_components.p,{children:`Pricing for this plan.`}),%s,_jsx(Note,{children:`Promotional pricing may apply.`})]})",
			t.Title, i+1, compiledComponent(t.Component))
	}
	sb.WriteString("]})]})}function MDXContent(props={}){const{wrapper:MDXLayout}={..._provideComponents(),...props.components};" +
		"return MDXLayout?_jsx(MDXLayout,{...props,children:_jsx(_createMdxContent,{...props})}):_createMdxContent(props)}" +
		"return{modelCostData,ModelCosts,ModelsTable,default:MDXContent};")
	return sb.String()
}

// compiledRecords renders the rows as the compiler does: keys in double
// quotes, strings in backticks, and fractions without a leading zero.
func compiledRecords(records []Record) string {
	num := func(v *float64) string {
		if v == nil {
			return "null"
		}
		s := strconv.FormatFloat(*v, 'f', -1, 64)
		if strings.HasPrefix(s, "0.") {
			s = s[1:]
		}
		return s
	}
	parts := make([]string, len(records))
	for i, r := range records {
		rec := "null"
		if r.Recommended != nil {
			rec = strconv.FormatBool(*r.Recommended)
		}
		parts[i] = fmt.Sprintf("{\"tier\":`%s`,\"model_uid\":`%s`,\"label\":`%s`,\"model_provider\":`%s`,"+
			"\"input_cost_per_million_usd\":%s,\"output_cost_per_million_usd\":%s,\"cache_write_cost_per_million_usd\":%s,"+
			"\"cache_read_cost_per_million_usd\":%s,\"credit_multiplier\":%s,\"is_recommended\":%s}",
			r.Tier, r.ModelUID, r.Label, r.ModelProvider, num(r.Input), num(r.Output), num(r.CacheWrite), num(r.CacheRead), num(r.Credit), rec)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

var (
	mdxTag       = regexp.MustCompile(`^<([A-Za-z][A-Za-z0-9_]*)((?:\s+[A-Za-z_][\w-]*=(?:"[^"]*"|\{[^}]*\}))*)\s*/?>`)
	mdxAttribute = regexp.MustCompile(`([A-Za-z_][\w-]*)=(?:"([^"]*)"|\{([^}]*)\})`)
)

// compiledComponent turns a Tab's MDX component tag into the compiled call,
// wrapped in the boundary the site's compiler adds around custom components.
// A tag with children, such as a Note, is rendered with its text.
func compiledComponent(tag string) string {
	m := mdxTag.FindStringSubmatch(tag)
	if m == nil {
		panic("fixture tab component is not a tag: " + tag)
	}
	var props []string
	for _, a := range mdxAttribute.FindAllStringSubmatch(m[2], -1) {
		if a[3] != "" {
			props = append(props, a[1]+":"+strings.TrimSpace(a[3]))
		} else {
			props = append(props, a[1]+":`"+a[2]+"`")
		}
	}
	if text := strings.TrimSpace(mdxTagText(tag)); text != "" {
		props = append(props, "children:`"+text+"`")
	}
	call := fmt.Sprintf("_jsx(%s,{%s})", m[1], strings.Join(props, ","))
	return fmt.Sprintf("_jsx(_MdxComponentBoundary,{name:`%s`,children:%s})", m[1], call)
}

func mdxTagText(tag string) string {
	open := strings.IndexByte(tag, '>')
	end := strings.LastIndex(tag, "</")
	if open == -1 || end <= open {
		return ""
	}
	return tag[open+1 : end]
}
