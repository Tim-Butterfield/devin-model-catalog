package devin_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Tim-Butterfield/devin-model-catalog/internal/devin"
	"github.com/Tim-Butterfield/devin-model-catalog/internal/testfixtures"
)

const devinEnterpriseKey = "ModelCosts|data=modelCostData|tier=TEAMS_TIER_DEVIN_ENTERPRISE"

// The compiled page and the MDX source publish the same catalog, so they must
// read as the same page.
func TestCompiledPageReadsLikeTheMDXSource(t *testing.T) {
	records, tabs := testfixtures.DefaultRecords(), testfixtures.DefaultTabs()
	mdx := parse(t, testfixtures.RenderDevinPage(records, tabs))
	html := parse(t, testfixtures.RenderDevinHTMLPage(records, tabs))

	if !reflect.DeepEqual(mdx.Datasets, html.Datasets) {
		t.Errorf("datasets differ:\nmdx:  %+v\nhtml: %+v", mdx.Datasets, html.Datasets)
	}
	if !reflect.DeepEqual(mdx.Records, html.Records) {
		t.Errorf("records differ:\nmdx:  %+v\nhtml: %+v", mdx.Records, html.Records)
	}
	if !reflect.DeepEqual(mdx.LongContextFamilies, html.LongContextFamilies) ||
		!reflect.DeepEqual(mdx.LongContextModelFamilies, html.LongContextModelFamilies) {
		t.Errorf("long-context rates differ:\nmdx:  %+v %+v\nhtml: %+v %+v",
			mdx.LongContextFamilies, mdx.LongContextModelFamilies, html.LongContextFamilies, html.LongContextModelFamilies)
	}
	if !reflect.DeepEqual(mdx.Legacy, html.Legacy) || html.LegacyErr != nil {
		t.Errorf("legacy rows differ (err %v)", html.LegacyErr)
	}
	if len(html.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", html.Warnings)
	}
	for _, raw := range html.RawRecords {
		if strings.Contains(string(raw), ":.") {
			t.Fatalf("raw rows must be valid JSON, got %s", raw)
		}
	}
}

func TestCompiledPageWithTheCurrentEnterpriseTier(t *testing.T) {
	p := parse(t, testfixtures.DevinHTMLPage())
	want := []string{"Self-serve", "Enterprise (ACUs)", "Legacy enterprise (credits)"}
	for i, d := range p.Datasets {
		if d.DisplayName != want[i] || !d.Supported {
			t.Errorf("dataset %d = %+v", i, d)
		}
	}
	ds, ok := p.Find(devinEnterpriseKey)
	if !ok || ds.ModelRowCount != 5 {
		t.Fatalf("enterprise dataset under the current tier: %+v", ds)
	}
	cat, err := devin.BuildCatalog(p, ds)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range cat.Observations {
		if o.CatalogUID == "adaptive" && strings.Contains(o.Metric, "price") {
			t.Errorf("enterprise Adaptive is variable-priced under the current tier code too; got %s", o.Metric)
		}
	}
	if _, ok := p.Find(proKey); !ok {
		t.Fatal("the self-serve identity must not change with the page's format")
	}
}

func TestCompiledTabTitleIsTheTabsOwn(t *testing.T) {
	page := testfixtures.DevinHTMLPage()
	moved := strings.Replace(page, "title:`Self-serve`,id:`tab-1`,children:[",
		"id:`tab-1`,children:[_jsx(Card,{title:`Decoy`}),_jsx(Note,{children:`x`})],title:`Self-serve`,more:[", 1)
	if moved == page {
		t.Fatal("fixture shape changed; the replacement did not apply")
	}
	p := parse(t, moved)
	if d := p.Datasets[0]; d.DisplayName != "Self-serve" || d.SourceKey != proKey {
		t.Fatalf("got %+v", d)
	}
}

func TestCompiledPageFailsClosed(t *testing.T) {
	full := testfixtures.DevinHTMLPage()
	src := testfixtures.CompiledDevinSource(testfixtures.DefaultRecords(), testfixtures.DefaultTabs(), testfixtures.DefaultLegacyModels)
	cases := map[string]string{
		"html with no compiled source": "<!DOCTYPE html><html><body><p>AI Models</p></body></html>",
		"cut inside the source":        full[:strings.Index(full, "claude-sonnet-4-6")],
		"no catalog array":             strings.Replace(full, "const modelCostData=", "const somethingElse=", 1),
		"no ModelCosts export":         strings.Replace(full, "return{modelCostData,ModelCosts,", "return{modelCostData,", 1),
		"no tabs":                      strings.Replace(full, "_jsxs(Tabs,{", "_jsxs(Steps,{", 1),
		// Inside the HTML the source is a JSON string, so its quotes are escaped.
		"a computed value":        strings.Replace(full, `\"input_cost_per_million_usd\":5,`, `\"input_cost_per_million_usd\":price(5),`, 1),
		"an identifier value":     strings.Replace(full, `\"input_cost_per_million_usd\":5,`, `\"input_cost_per_million_usd\":five,`, 1),
		"a template substitution": strings.Replace(full, "`Claude Opus 5 Medium`", "`Claude Opus ${n} Medium`", 1),
		"a computed array":        strings.Replace(full, "}];const ModelCosts=", "}].filter(Boolean);const ModelCosts=", 1),
		"two different catalogs":  testfixtures.WrapCompiledSource(src) + testfixtures.WrapCompiledSource(strings.Replace(src, "Claude Opus 5 High", "Claude Opus 5 Max", 1)),
		"empty catalog":           testfixtures.RenderDevinHTMLPage([]testfixtures.Record{}, testfixtures.DefaultTabs()),
	}
	for name, doc := range cases {
		if doc == full {
			t.Errorf("%s: fixture shape changed; the change did not apply", name)
			continue
		}
		if _, err := devin.ParsePage(doc); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCompiledDisplayFilterChangeWarns(t *testing.T) {
	page := strings.Replace(testfixtures.DevinHTMLPage(), "model.label.includes(`[dev]`)", "model.label.startsWith(`dev:`)", 1)
	if p := parse(t, page); len(p.Warnings) == 0 {
		t.Fatal("a changed display filter should produce a warning")
	}
}

func TestCompiledLegacyTableIsRead(t *testing.T) {
	p := parse(t, testfixtures.DevinHTMLPage())
	ds, ok := p.Find(legacyKey)
	if !ok || !ds.Supported || ds.ModelRowCount != 7 {
		t.Fatalf("legacy dataset: %+v (err %v)", ds, p.LegacyErr)
	}
}
